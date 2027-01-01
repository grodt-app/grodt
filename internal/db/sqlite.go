package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
)

// DB is Grodt's database: one SQLite file, written through a single connection and read through several.
type DB struct {
	dir   string
	write *sql.DB
	read  *sql.DB
}

// Open opens the database in dir, creating the folder (mode 0700) when it is missing. The file is dir/grodt.db.
func Open(ctx context.Context, dir string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "grodt.db")
	write, err := sql.Open("sqlite", "file:"+path+
		"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"+
		"&_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	write.SetMaxOpenConns(1)
	read, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)"+
		"&_pragma=busy_timeout(10000)&_pragma=query_only(1)")
	if err != nil {
		write.Close()
		return nil, err
	}
	read.SetMaxOpenConns(4)
	if err := write.PingContext(ctx); err != nil {
		write.Close()
		read.Close()
		return nil, err
	}
	if err := read.PingContext(ctx); err != nil {
		write.Close()
		read.Close()
		return nil, err
	}
	return &DB{dir: dir, write: write, read: read}, nil
}

// Close closes both pools.
func (d *DB) Close() error {
	err := d.read.Close()
	if writeErr := d.write.Close(); err == nil {
		err = writeErr
	}
	return err
}

// Dir returns the folder that holds the database file.
func (d *DB) Dir() string { return d.dir }

// CopyTo writes a consistent copy of the database to path, which must not exist, with VACUUM INTO on a connection of
// its own, which takes only a read transaction: writes go on while it copies.
func (d *DB) CopyTo(ctx context.Context, path string) error {
	copyDB, err := sql.Open("sqlite", "file:"+filepath.Join(d.dir, "grodt.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	copyDB.SetMaxOpenConns(1)
	if _, err := copyDB.ExecContext(ctx, "VACUUM INTO ?1", path); err != nil {
		copyDB.Close()
		return err
	}
	return copyDB.Close()
}

// The write connection is taken before a write waits on a statement, so that a write outside an open transaction ends
// in a clear error rather than a wait that never ends.
var writeWait = 30 * time.Second

var errWriteWait = errors.New("waited 30s for the write connection: is a write running outside the open transaction?")

func (d *DB) conn(ctx context.Context) (*sql.Conn, error) {
	wctx, cancel := context.WithTimeout(ctx, writeWait)
	conn, err := d.write.Conn(wctx)
	expired := wctx.Err() == context.DeadlineExceeded
	cancel()
	if err != nil {
		if expired {
			return nil, errWriteWait
		}
		return nil, err
	}
	return conn, nil
}

// waitWrite takes the write connection and gives it straight back, for statements the pool must run itself: it fails
// with errWriteWait when the write connection stays busy for writeWait.
func (d *DB) waitWrite(ctx context.Context) error {
	conn, err := d.conn(ctx)
	if err != nil {
		return err
	}
	conn.Close()
	return nil
}

// Exec runs a statement on the write connection.
func (d *DB) Exec(ctx context.Context, query string, args ...any) (CommandTag, error) {
	conn, err := d.conn(ctx)
	if err != nil {
		return CommandTag{}, err
	}
	defer conn.Close()
	return execOn(ctx, conn, query, args...)
}

// Query runs a SELECT on the read pool and any other statement on the write connection.
func (d *DB) Query(ctx context.Context, query string, args ...any) (*Rows, error) {
	if isSelect(query) {
		return queryOn(ctx, d.read, query, args...)
	}
	conn, err := d.conn(ctx)
	if err != nil {
		return &Rows{err: err}, err
	}
	rows, err := queryOn(ctx, conn, query, args...)
	if err != nil {
		conn.Close()
		return rows, err
	}
	rows.release = func() { conn.Close() }
	return rows, nil
}

// QueryRow runs a SELECT on the read pool and any other statement on the write connection.
func (d *DB) QueryRow(ctx context.Context, query string, args ...any) *Row {
	if isSelect(query) {
		return queryRowOn(ctx, d.read, query, args...)
	}
	conn, err := d.conn(ctx)
	if err != nil {
		return &Row{err: err}
	}
	row := queryRowOn(ctx, conn, query, args...)
	row.release = func() { conn.Close() }
	return row
}

// ExecContext runs a statement on the write connection, for the generated code of sqlc.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	conn, err := d.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.ExecContext(ctx, rewrite(query), convertArgs(args)...)
}

// PrepareContext prepares a statement for the generated code of sqlc: a SELECT on the read pool, anything else on the
// write connection, as Query decides.
func (d *DB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	if isSelect(query) {
		return d.read.PrepareContext(ctx, rewrite(query))
	}
	if err := d.waitWrite(ctx); err != nil {
		return nil, err
	}
	return d.write.PrepareContext(ctx, rewrite(query))
}

// QueryContext runs a statement for the generated code of sqlc: a SELECT on the read pool, anything else on the write
// connection, as Query decides.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if isSelect(query) {
		return d.read.QueryContext(ctx, rewrite(query), convertArgs(args)...)
	}
	if err := d.waitWrite(ctx); err != nil {
		return nil, err
	}
	return d.write.QueryContext(ctx, rewrite(query), convertArgs(args)...)
}

// QueryRowContext runs a statement for the generated code of sqlc: a SELECT on the read pool, anything else on the
// write connection, as QueryRow decides.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	// A *sql.Row cannot carry the wait's error, so a non-SELECT here waits on the pool without the guard.
	if isSelect(query) {
		return d.read.QueryRowContext(ctx, rewrite(query), convertArgs(args)...)
	}
	return d.write.QueryRowContext(ctx, rewrite(query), convertArgs(args)...)
}

// Begin starts a transaction on the write connection. A statement outside it cannot write until it ends.
func (d *DB) Begin(ctx context.Context) (*Tx, error) {
	conn, err := d.conn(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	t := &Tx{tx: tx, conn: conn}
	t.root = t
	return t, nil
}

// Querier is what a database and a transaction share: a statement or a transaction is written the same way. It has the
// methods the generated code of sqlc calls, so that a Querier is a q.DBTX.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (*Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) *Row
	Begin(ctx context.Context) (*Tx, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Tx is a transaction on the write connection, or a savepoint inside one.
type Tx struct {
	tx     *sql.Tx
	conn   *sql.Conn
	name   string
	root   *Tx
	closed atomic.Bool

	// savepoints counts the savepoints made under the top-level transaction, for their names.
	savepoints int
}

// ErrTxClosed is returned by a transaction that already committed or rolled back.
var ErrTxClosed = errors.New("transaction already closed")

// Commit commits the transaction, or releases the savepoint.
func (t *Tx) Commit(ctx context.Context) error {
	if t.name != "" {
		if t.closed.Swap(true) {
			return ErrTxClosed
		}
		_, err := t.tx.ExecContext(ctx, "RELEASE "+t.name)
		return err
	}
	if t.closed.Swap(true) {
		return ErrTxClosed
	}
	err := t.tx.Commit()
	if t.conn != nil {
		t.conn.Close()
	}
	return err
}

// Rollback rolls the transaction back, or the savepoint. Once it or Commit has run, it does nothing and returns
// ErrTxClosed, so that defer tx.Rollback(ctx) is safe.
func (t *Tx) Rollback(ctx context.Context) error {
	if t.name != "" {
		if t.closed.Swap(true) {
			return ErrTxClosed
		}
		if _, err := t.tx.ExecContext(ctx, "ROLLBACK TO "+t.name); err != nil {
			return err
		}
		_, err := t.tx.ExecContext(ctx, "RELEASE "+t.name)
		return err
	}
	if t.closed.Swap(true) {
		return ErrTxClosed
	}
	err := t.tx.Rollback()
	if t.conn != nil {
		t.conn.Close()
	}
	return err
}

// Exec runs a statement in the transaction.
func (t *Tx) Exec(ctx context.Context, query string, args ...any) (CommandTag, error) {
	if t.closed.Load() {
		return CommandTag{}, ErrTxClosed
	}
	return execOn(ctx, t.tx, query, args...)
}

// Query runs a statement in the transaction.
func (t *Tx) Query(ctx context.Context, query string, args ...any) (*Rows, error) {
	if t.closed.Load() {
		return &Rows{err: ErrTxClosed}, ErrTxClosed
	}
	return queryOn(ctx, t.tx, query, args...)
}

// QueryRow runs a statement in the transaction.
func (t *Tx) QueryRow(ctx context.Context, query string, args ...any) *Row {
	if t.closed.Load() {
		return &Row{err: ErrTxClosed}
	}
	return queryRowOn(ctx, t.tx, query, args...)
}

// ExecContext runs a statement in the transaction, for the generated code of sqlc.
func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, rewrite(query), convertArgs(args)...)
}

// PrepareContext prepares a statement in the transaction, for the generated code of sqlc.
func (t *Tx) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return t.tx.PrepareContext(ctx, rewrite(query))
}

// QueryContext runs a statement in the transaction, for the generated code of sqlc.
func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, rewrite(query), convertArgs(args)...)
}

// QueryRowContext runs a statement in the transaction, for the generated code of sqlc.
func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, rewrite(query), convertArgs(args)...)
}

// Begin starts a savepoint in the transaction.
func (t *Tx) Begin(ctx context.Context) (*Tx, error) {
	if t.closed.Load() {
		return nil, ErrTxClosed
	}
	t.root.savepoints++
	name := "sp" + strconv.Itoa(t.root.savepoints)
	if _, err := t.tx.ExecContext(ctx, "SAVEPOINT "+name); err != nil {
		return nil, err
	}
	return &Tx{tx: t.tx, name: name, root: t.root}, nil
}

// BeginFunc begins a transaction, runs fn in it, commits when fn returns nil and rolls back otherwise, a panic in fn
// included, so that the write connection is always given back.
func BeginFunc(ctx context.Context, q interface {
	Begin(context.Context) (*Tx, error)
}, fn func(*Tx) error) error {
	tx, err := q.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CommandTag is what a statement that returns no rows answers with.
type CommandTag struct {
	rows int64
}

// RowsAffected returns how many rows the statement wrote, or how many it read when it is a query.
func (t CommandTag) RowsAffected() int64 { return t.rows }

// Rows are the rows a query returned. A failed query still gives one, whose Next is false and whose Err is the
// query's error.
type Rows struct {
	rows    *sql.Rows
	err     error
	release func()
}

// Next prepares the next row for Scan.
func (r *Rows) Next() bool {
	if r.err != nil || r.rows == nil {
		return false
	}
	return r.rows.Next()
}

// Scan fills dest from the current row.
func (r *Rows) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if r.rows == nil {
		return errors.New("no rows")
	}
	return r.rows.Scan(scanDest(dest)...)
}

// Err returns the error that ended the rows, if any.
func (r *Rows) Err() error {
	if r.err != nil {
		return r.err
	}
	if r.rows == nil {
		return nil
	}
	return r.rows.Err()
}

// Close releases the rows.
func (r *Rows) Close() {
	if r.rows != nil {
		r.rows.Close()
	}
	if r.release != nil {
		r.release()
		r.release = nil
	}
}

// Row is one row of a query, read with Scan.
type Row struct {
	row     *sql.Row
	err     error
	release func()
}

// ErrNoRows is returned by Scan when the query found no row.
var ErrNoRows = sql.ErrNoRows

// Scan fills dest from the row.
func (r *Row) Scan(dest ...any) error {
	if r.release != nil {
		defer r.release()
	}
	if r.err != nil {
		return r.err
	}
	return r.row.Scan(scanDest(dest)...)
}

// CollectableRow is a row that Scan fills.
type CollectableRow interface {
	Scan(dest ...any) error
}

// RowToFunc reads one row into a value.
type RowToFunc[T any] func(row CollectableRow) (T, error)

// RowTo scans a row of one column into a value.
func RowTo[T any](row CollectableRow) (T, error) {
	var v T
	err := row.Scan(&v)
	return v, err
}

// CollectRows reads every row with fn, closes rows, and returns the rows' error.
func CollectRows[T any](rows *Rows, fn RowToFunc[T]) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := fn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ForEachRow scans every row into scans and calls fn; the tag counts the rows read.
func ForEachRow(rows *Rows, scans []any, fn func() error) (CommandTag, error) {
	defer rows.Close()
	var n int64
	for rows.Next() {
		if err := rows.Scan(scans...); err != nil {
			return CommandTag{}, err
		}
		if err := fn(); err != nil {
			return CommandTag{}, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return CommandTag{}, err
	}
	return CommandTag{rows: n}, nil
}

// IsUniqueViolation reports whether err is SQLite's UNIQUE or PRIMARY KEY violation.
func IsUniqueViolation(err error) bool {
	return hasSQLiteCode(err, 2067) || hasSQLiteCode(err, 1555)
}

// IsForeignKeyViolation reports whether err is SQLite's foreign key violation.
func IsForeignKeyViolation(err error) bool {
	return hasSQLiteCode(err, 787)
}

func hasSQLiteCode(err error, code int) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code() == code
}

// execer is what a database, a connection and a transaction share.
type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func execOn(ctx context.Context, e execer, query string, args ...any) (CommandTag, error) {
	res, err := e.ExecContext(ctx, rewrite(query), convertArgs(args)...)
	if err != nil {
		return CommandTag{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return CommandTag{}, err
	}
	return CommandTag{rows: n}, nil
}

func queryOn(ctx context.Context, e execer, query string, args ...any) (*Rows, error) {
	rows, err := e.QueryContext(ctx, rewrite(query), convertArgs(args)...)
	if err != nil {
		return &Rows{err: err}, err
	}
	return &Rows{rows: rows}, nil
}

func queryRowOn(ctx context.Context, e execer, query string, args ...any) *Row {
	return &Row{row: e.QueryRowContext(ctx, rewrite(query), convertArgs(args)...)}
}

// isSelect reports whether the statement's first keyword, after spaces and -- comments, is SELECT.
func isSelect(query string) bool {
	s := strings.TrimLeft(query, " \t\r\n")
	for strings.HasPrefix(s, "--") {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return false
		}
		s = strings.TrimLeft(s[i+1:], " \t\r\n")
	}
	return len(s) >= len("SELECT") && strings.EqualFold(s[:len("SELECT")], "SELECT")
}

// rewrite turns $1 into ?1, the placeholders SQLite takes, leaving quoted text and comments alone.
func rewrite(query string) string {
	var b strings.Builder
	b.Grow(len(query))
	for i := 0; i < len(query); {
		switch query[i] {
		case '\'', '"':
			quote := query[i]
			j := i + 1
			for j < len(query) {
				if query[j] == quote {
					if j+1 < len(query) && query[j+1] == quote {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			b.WriteString(query[i:j])
			i = j
		case '-':
			if i+1 < len(query) && query[i+1] == '-' {
				j := i
				for j < len(query) && query[j] != '\n' {
					j++
				}
				b.WriteString(query[i:j])
				i = j
			} else {
				b.WriteByte(query[i])
				i++
			}
		case '$':
			j := i + 1
			for j < len(query) && query[j] >= '0' && query[j] <= '9' {
				j++
			}
			if j == i+1 {
				b.WriteByte(query[i])
				i++
				continue
			}
			b.WriteByte('?')
			b.WriteString(query[i+1 : j])
			i = j
		default:
			b.WriteByte(query[i])
			i++
		}
	}
	return b.String()
}
