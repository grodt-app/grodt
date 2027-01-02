// Command grodt is the Grodt core server.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	grodt "github.com/grodt-app/grodt"
	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/installs"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/server"
	"github.com/grodt-app/grodt/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// command is one of the binary's commands.
type command struct {
	name    string // the name it is run with
	console bool   // its output is for a person at the console: the answer, or one line saying why not
	usage   string // its arguments in the usage line, after its name
	run     func(args []string) error
}

// commands are the binary's commands, in the order the usage line lists them, as it always has. They are set in init,
// because a command's run may print the usage, which lists them.
var commands []command

func init() {
	commands = []command{
		{name: "serve", run: func(args []string) error { wantArgs(0, args); return serve(false) }},
		{name: "demo", run: func(args []string) error { wantArgs(0, args); return demo() }},
		{name: "migrate", run: func(args []string) error { wantArgs(0, args); return migrate() }},
		{name: "routes", run: func(args []string) error { wantArgs(0, args); return routes() }},
		{name: "health", console: true, run: func(args []string) error { wantArgs(0, args); return health() }},
		{name: "install", console: true, run: func(args []string) error { wantArgs(0, args); return printInstall() }},
		{name: "setup-code", console: true, run: func(args []string) error { wantArgs(0, args); return printSetupCode() }},
		{name: "create-user", console: true, usage: "<username>", run: func(args []string) error { wantArgs(1, args); return createUser(args[0]) }},
		{name: "reset-password", console: true, usage: "<username>", run: func(args []string) error { wantArgs(1, args); return resetPassword(args[0]) }},
		// An equity without a market-data provider, and, until plugins can create theirs, any other kind.
		{name: "create-instrument", console: true, usage: "<kind> <symbol> <exchange> <currency> <name>", run: func(args []string) error {
			wantArgs(5, args)
			return createInstrument(args[0], args[1], args[2], args[3], args[4])
		}},
		{name: "restore", console: true, usage: "[--replace] [--yes] [--unencrypted] <file>", run: restore},
		{name: "rollback", console: true, usage: "<version> <since>", run: func(args []string) error { wantArgs(2, args); return rollback(args) }},
		{name: "updater", run: func(args []string) error { wantArgs(0, args); return runUpdater(args) }},
	}
}

// find returns the command named name, and false when there is none.
func find(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

// wantArgs prints the usage and exits with 2 unless got has n arguments.
func wantArgs(n int, got []string) {
	if len(got) != n {
		usage()
	}
}

// usageLine is the usage line: every command with its arguments, in their order.
func usageLine() string {
	parts := make([]string, 0, len(commands))
	for _, c := range commands {
		name := c.name
		if c.usage != "" {
			name += " " + c.usage
		}
		parts = append(parts, "grodt "+name)
	}
	return "usage: " + strings.Join(parts, " | ")
}

// usage prints the usage line and exits with 2.
func usage() {
	fmt.Fprintln(os.Stderr, usageLine())
	os.Exit(2)
}

func main() {
	var name string
	var args []string
	if len(os.Args) > 1 {
		name, args = os.Args[1], os.Args[2:]
	}
	cmd, ok := find(name)
	defaultLevel := "info"
	if ok && cmd.console { // its output is for a person at the console: the answer, or one line saying why not
		defaultLevel = "warn"
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(env("LOG_LEVEL", defaultLevel))); err != nil {
		fmt.Fprintln(os.Stderr, "LOG_LEVEL must be debug, info, warn or error:", err)
		os.Exit(2)
	}
	slog.SetLogLoggerLevel(level)

	if !ok {
		usage()
	}
	if err := cmd.run(args); err != nil {
		if cmd.console {
			fmt.Fprintf(os.Stderr, "grodt %s: %v\n", name, err)
		} else {
			slog.Error("grodt stopped", "err", err)
		}
		os.Exit(1)
	}
}

// serve runs the server on DATA_DIR. It holds the folder's lock for as long as it runs, applies the migrations the
// folder's database is missing, and backs the database up first when some are missing, so that an update leaves a way
// back.
func serve(demo bool) error {
	webApp, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	dir := dataFolder()
	if os.Getenv("DATABASE_URL") != "" {
		slog.Warn(fmt.Sprintf("DATABASE_URL is no longer read: Grodt keeps its data in DATA_DIR (%s)", dir))
	}
	// ORIGINS: allowed origins besides the server's own, separated by commas or spaces.
	origins := strings.Fields(strings.ReplaceAll(os.Getenv("ORIGINS"), ",", " "))
	// TRUSTED_PROXIES: proxies in front of the server, as IP addresses or CIDR ranges, separated by commas or spaces.
	trustedProxies, err := server.ParseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	release, err := lockData(dir, fmt.Sprintf("another Grodt is already running on this data (%s)", dir))
	if err != nil {
		return err
	}
	defer release()
	d, err := open()
	if err != nil {
		return err
	}
	defer d.Close()
	if err := migrateInto(d); err != nil {
		return err
	}
	// Printed rather than logged, so that no LOG_LEVEL hides it.
	code, err := auth.NewSetupCode(context.Background(), d)
	if err != nil {
		return fmt.Errorf("making a setup code: %w", err)
	}
	if code != "" {
		fmt.Printf("\nNo user exists yet. Open Grodt in a browser and create the first user with this code.\nOnly the newest code printed works.\n\n    Setup code: %s\n\n", code)
	}
	pluginsDir := pluginFolder()
	cacheDir := cacheFolder()
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		slog.Warn("the plugin cache cannot be made", "dir", cacheDir, "err", err)
	}
	// GRODT_TEST_FX_URL and GRODT_TEST_NOW: the address of a fake Frankfurter, and the clock every handler and job
	// reads (RFC 3339), so that no test asks the real one or depends on the wall clock. Only for tests.
	fxJob := &fx.Job{DB: d, URL: env("GRODT_TEST_FX_URL", fx.Frankfurter)}
	testNow, err := nowClock()
	if err != nil {
		return err
	}
	// GRODT_TEST_JOBS: a folder; adds the acceptance tests' jobs and makes the scheduler fast. Only for tests.
	// GRODT_TEST_GITHUB_URL: the address of a fake GitHub API, so that no test asks github.com. Only for tests.
	// GRODT_TEST_FAST_INSTALLS=1: the install loop's times shrink from minutes and half a minute to seconds, so that
	// the acceptance tests wait seconds, not half a minute. Only for tests.
	installTimes := server.InstallTimes{}
	if os.Getenv("GRODT_TEST_FAST_INSTALLS") == "1" {
		installTimes = server.InstallTimes{Sync: 500 * time.Millisecond, Retry: 2 * time.Second, Settle: 2 * time.Second}
	}
	s, err := server.New(server.Config{Version: version, Origins: origins, TrustedProxies: trustedProxies,
		PluginsDir: pluginsDir, CacheDir: cacheDir, BackupDir: backupFolder(), WebApp: webApp, DB: d,
		TestJobs: os.Getenv("GRODT_TEST_JOBS"), FX: fxJob, Now: testNow,
		GitHubURL: env("GRODT_TEST_GITHUB_URL", installs.GitHubAPI), InstallTimes: installTimes,
		UpdaterSocket: filepath.Join(env("UPDATER_DIR", "/updater"), "updater.sock"), Demo: demo})
	if err != nil {
		return fmt.Errorf("ORIGINS: %w", err)
	}
	logPlugins(pluginsDir, cacheDir, s.Plugins())
	// SIGINT and SIGTERM stop the server cleanly: the jobs and the plugin loops end, HTTP drains, the plugin
	// processes stop, and the database closes and the lock is released by the defers below.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := s.StartJobs(ctx); err != nil {
		return fmt.Errorf("declaring the jobs: %w", err)
	}
	go s.RunPlugins(ctx)
	go s.RunInstalls(ctx)
	// PORT=0 listens on a free port, which the line "listening" names; it is logged once the server listens.
	host := env("HOST", "127.0.0.1")
	l, err := net.Listen("tcp", net.JoinHostPort(host, env("PORT", "8080")))
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(host, strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	slog.Info("listening", "addr", addr, "version", version)
	// No WriteTimeout: a plugin call may answer after minutes, and a backup download runs for long.
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			slog.Warn("the server did not stop cleanly", "err", err)
		}
	}()
	err = srv.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		<-done // drained, or its deadline, before the plugins and the database close
		s.Close()
		slog.Info("stopped")
		return nil
	}
	return err
}

// pluginFolder is PLUGINS_DIR, the plugin folder, for development, or "" when it is not set: there is no plugin
// folder then.
func pluginFolder() string { return os.Getenv("PLUGINS_DIR") }

// dataFolder is DATA_DIR, the data folder, or the folder data beside the binary.
func dataFolder() string { return folder("DATA_DIR", "data") }

// cacheFolder is PLUGIN_CACHE_DIR, the plugin cache, or the folder plugins in the data folder.
func cacheFolder() string {
	if dir := os.Getenv("PLUGIN_CACHE_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(dataFolder(), "plugins")
}

// backupFolder is BACKUP_DIR, the local folder backups are stored in, or the folder backups in the data folder.
func backupFolder() string {
	if dir := os.Getenv("BACKUP_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(dataFolder(), "backups")
}

// folder is the folder the variable key names, or the folder name beside the binary.
func folder(key, name string) string {
	if dir := os.Getenv(key); dir != "" {
		return dir
	}
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(exe), name)
}

// logPlugins says where the plugins are read from, and logs every manifest that is not valid, from the server's scan.
func logPlugins(folder, cache string, found []plugins.Found) {
	if folder == "" {
		folder = "none"
	}
	slog.Info("plugins found", "folder", folder, "cache", cache, "count", len(found))
	for _, f := range found {
		if f.Err != nil {
			slog.Warn("a plugin's manifest is not valid", "plugin", f.Folder, "err", f.Err)
		}
	}
}

// health asks the server running on HOST and PORT for GET /api/v1/health and fails unless it answers 200, for the
// container's health check: the image has no curl.
func health() error {
	host := env("HOST", "127.0.0.1")
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() { // 0.0.0.0 listens on loopback too
		host = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(host, env("PORT", "8080")) + "/api/v1/health"
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var h api.Health
	json.NewDecoder(resp.Body).Decode(&h)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d %q", url, resp.StatusCode, h.Status)
	}
	return nil
}

// routes prints every route of the server with who may call it.
func routes() error {
	s, err := server.New(server.Config{Version: version, FX: &fx.Job{}})
	if err != nil {
		return err
	}
	for _, r := range s.Routes() {
		fmt.Printf("%-7s %s\n", r.Access, r.Pattern)
	}
	return nil
}

// printInstall writes the install script with the image's version pinned.
func printInstall() error {
	_, err := fmt.Print(strings.Replace(grodt.Install, "@TAG@", strings.TrimPrefix(version, "v"), 1))
	return err
}

// printSetupCode prints a new setup code while no user exists, and nothing otherwise. It opens the data folder's
// database with openForCommand: it runs beside a server, and refuses data an older or a newer Grodt made.
func printSetupCode() error {
	d, err := openForCommand()
	if err != nil {
		return err
	}
	defer d.Close()
	code, err := auth.NewSetupCode(context.Background(), d)
	if err != nil {
		return fmt.Errorf("making a setup code: %w", err)
	}
	if code != "" {
		fmt.Println(code)
	}
	return nil
}

// createUser creates a user with a password read by readPassword. It opens the data
// folder's database with openForCommand: it runs beside a server, and refuses data an older or a newer Grodt made.
func createUser(username string) error {
	d, err := openForCommand()
	if err != nil {
		return err
	}
	defer d.Close()
	password, err := readPassword()
	if err != nil {
		return err
	}
	first, err := auth.CreateUser(context.Background(), d, username, password)
	if err != nil {
		return err
	}
	if first {
		fmt.Printf("Created %s, the first user. The setup code no longer works.\n", username)
	} else {
		fmt.Printf("Created %s.\n", username)
	}
	return nil
}

// resetPassword sets a user's password, read by readPassword, and ends all of their sessions. It opens the data
// folder's database with openForCommand: it runs beside a server, and refuses data an older or a newer Grodt made.
func resetPassword(username string) error {
	d, err := openForCommand()
	if err != nil {
		return err
	}
	defer d.Close()
	password, err := readPassword()
	if err != nil {
		return err
	}
	if err := auth.ResetPassword(context.Background(), d, username, password); err != nil {
		return err
	}
	fmt.Printf("Set a new password for %s and logged them out everywhere.\n", username)
	return nil
}

// createInstrument creates an instrument with ledger.CreateInstrument and prints its id. exchange is a MIC code, or
// "" for none, which only a kind other than equity may have. It opens the data folder's database with
// openForCommand: it runs beside a server, and refuses data an older or a newer Grodt made.
func createInstrument(kind, symbol, exchange, currency, name string) error {
	d, err := openForCommand()
	if err != nil {
		return err
	}
	defer d.Close()
	id, err := ledger.New(d).CreateInstrument(context.Background(), kind, symbol, exchange, name, currency)
	var invalid ledger.Invalid
	if errors.As(err, &invalid) {
		var problems []string
		for field, problem := range invalid {
			problems = append(problems, field+": "+problem)
		}
		slices.Sort(problems)
		return errors.New(strings.Join(problems, "; "))
	} else if err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

// readPassword asks for a password twice without echoing it when standard input is a terminal; otherwise it reads one
// line of standard input, for scripts.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := readLine()
		if err != nil {
			return "", fmt.Errorf("reading the password from standard input: %w", err)
		}
		return line, nil
	}
	var typed [2]string
	for i, prompt := range []string{"Password: ", "The same password again: "} {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", fmt.Errorf("reading the password: %w", err)
		}
		typed[i] = string(b)
	}
	if typed[0] != typed[1] {
		return "", errors.New("the two passwords differ; nothing was changed")
	}
	return typed[0], nil
}

// stdin is standard input, read a line at a time by readLine.
var stdin = bufio.NewReader(os.Stdin)

// readLine reads one line of standard input, without its line ending.
func readLine() (string, error) {
	line, err := stdin.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
}

// sentences is an error said in whole sentences, as the spec words it, printed as it is.
type sentences string

func (s sentences) Error() string { return string(s) }

// readPassphrase asks for a backup's passphrase once without echoing it when standard input is a terminal; otherwise
// it reads one line of standard input, for scripts.
func readPassphrase() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := readLine()
		if err != nil {
			return "", fmt.Errorf("reading the passphrase from standard input: %w", err)
		}
		return line, nil
	}
	fmt.Fprint(os.Stderr, "The backup's passphrase: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("reading the passphrase: %w", err)
	}
	return string(b), nil
}

// restore restores the backup file that args name into DATA_DIR, putting its database file in place of the folder's
// into a folder with no database, or, with --replace, in place of the database it holds, once "replace"
// has been typed (or with --yes). A backup sealed with age, named ….age or starting with age's header, is opened
// first with the passphrase stored in that database, when there is one; otherwise, or when that one does not open it,
// with the passphrase read by readPassphrase. A backup that is not sealed is refused over a database that has a
// passphrase, unless --unencrypted says where it came from: someone who can write to where backups are kept could have
// made it. It says which passphrase the backup brought back, or that it brought none. Anything that fails changes
// nothing.
func restore(args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	replace := flags.Bool("replace", false, "")
	yes := flags.Bool("yes", false, "")
	unencrypted := flags.Bool("unencrypted", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		return errors.New("usage: grodt restore [--replace] [--yes] [--unencrypted] <file>")
	}
	file := flags.Arg(0)
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	var r io.Reader = br
	sealed := strings.HasSuffix(file, backup.SealedSuffix) || backup.IsSealed(br)
	ctx := context.Background()
	stored := ""
	if _, err := os.Stat(filepath.Join(dataFolder(), "grodt.db")); err == nil {
		var readErr error
		if d, err := open(); err != nil {
			readErr = err
		} else {
			stored, readErr = backup.LoadPassphrase(ctx, d)
			d.Close()
		}
		if readErr != nil {
			// A damaged database is the main reason to restore: go on without its passphrase.
			fmt.Fprintf(os.Stderr, "Could not read the passphrase stored in the database to be replaced (%v); it will be asked for.\n", readErr)
			stored = ""
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A plain backup over a database with a passphrase could have been planted where backups are kept, by someone who
	// can write there and made it: it takes --unencrypted to say where it came from.
	if stored != "" && !sealed && !*unencrypted {
		return sentences("This backup is not encrypted, but the database it replaces has a passphrase. " +
			"Someone who can write to where backups are kept could have made it. " +
			"Restore it only if you know where it came from, with --unencrypted. Nothing was changed.")
	}
	if sealed {
		interactive := term.IsTerminal(int(os.Stdin.Fd()))
		typed := ""
		if !interactive { // always read the line, so that a script's input stays the same
			if typed, err = readLine(); err != nil {
				return fmt.Errorf("reading the passphrase from standard input: %w", err)
			}
		}
		// The reader peeked at the file's header: opening reads it again from the start.
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		var typedErr error
		var usedStored bool
		r, usedStored, err = backup.Open(f, stored, func() (string, error) {
			if !interactive {
				return typed, nil
			}
			passphrase, err := readPassphrase()
			typedErr = err
			return passphrase, err
		})
		switch {
		case typedErr != nil:
			return typedErr
		case usedStored:
			fmt.Fprintln(os.Stderr, "Opened with the passphrase stored in this database.")
		case errors.Is(err, backup.ErrWrongPassphrase):
			return sentences("Wrong passphrase, or not a Grodt backup. Nothing was changed.")
		case err != nil:
			return fmt.Errorf("%w; nothing was changed", err)
		}
	}
	confirm := func(path string) error {
		fmt.Fprintf(os.Stderr, "%s holds a database, which --replace replaces.\n", path)
		if *yes {
			return nil
		}
		fmt.Fprint(os.Stderr, "Type replace to replace it and restore the backup: ")
		typed, err := readLine()
		if err != nil {
			return err
		}
		if typed == "" {
			return errors.New("nothing was typed; type replace, or give --yes")
		}
		if typed != "replace" {
			return errors.New("the word typed is not replace")
		}
		return nil
	}
	m, err := backup.Restore(ctx, dataFolder(), r, backup.Options{Replace: *replace, Confirm: confirm})
	if errors.Is(err, backup.ErrNotBackup) {
		return fmt.Errorf("%s is not a Grodt backup; nothing was changed", file)
	} else if err != nil {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	fmt.Printf("Restored a backup made by Grodt %s on %s.\nEvery user logs in again.\n",
		m.Version, m.CreatedAt.UTC().Format("2006-01-02 15:04:05 UTC"))
	d, err := open()
	if err != nil {
		return err
	}
	restored, err := backup.LoadPassphrase(ctx, d)
	d.Close()
	if err != nil {
		return fmt.Errorf("reading the passphrase the backup brought back: %w", err)
	}
	if restored == "" {
		fmt.Println("This backup has no passphrase: new backups are not encrypted until you generate one on Settings → Backups.")
	} else if stored != "" && restored != stored {
		fmt.Println("This backup brings back its own passphrase: new backups are sealed with the one that opened it, not with the one this database had.")
	}
	return nil
}

// lockData takes the data folder's lock, saying lockedMsg when another Grodt holds it, and removes the copies a
// stopped run left, saying so. The caller defers the release.
func lockData(dir, lockedMsg string) (release func(), err error) {
	release, err = db.LockDir(dir)
	if err != nil {
		if errors.Is(err, db.ErrLocked) {
			return nil, errors.New(lockedMsg)
		}
		return nil, err
	}
	removed, err := backup.RemoveLeftovers(dir)
	for _, name := range removed {
		slog.Info("removed a copy a stopped run left", "file", name)
	}
	if err != nil {
		slog.Warn("a copy a stopped run left cannot be removed", "err", err)
	}
	return release, nil
}

// migrate applies the migrations DATA_DIR's database is missing, and backs it up first when some are applied and some
// are missing, so that an update leaves a way back. It holds the folder's lock, and refuses while a server
// runs.
func migrate() error {
	dir := dataFolder()
	release, err := lockData(dir, "a Grodt server is running on this data: stop the server first")
	if err != nil {
		return err
	}
	defer release()
	d, err := open()
	if err != nil {
		return err
	}
	defer d.Close()
	// GRODT_TEST_MIGRATE_UP_TO: a migration's file name; migrates only up to it, with no backup. Only for tests.
	if upTo := os.Getenv("GRODT_TEST_MIGRATE_UP_TO"); upTo != "" {
		return db.MigrateUpTo(context.Background(), d, upTo)
	}
	return migrateInto(d)
}

// migrateInto backs the database up when some migrations are applied and some are missing, then applies the missing
// ones. When that backup fails, nothing is migrated.
func migrateInto(d *db.DB) error {
	ctx := context.Background()
	if err := refuseNewer(ctx, d); err != nil {
		return err
	}
	applied, missing, err := db.Missing(ctx, d)
	if err != nil {
		return err
	}
	if applied && len(missing) > 0 {
		name, err := backup.BeforeMigrating(ctx, d, version, backupFolder())
		if err != nil {
			return fmt.Errorf("backing up before migrating, so nothing was migrated: %w", err)
		}
		slog.Info("backed up before migrating", "file", name, "migrations", len(missing))
	}
	if err := db.Migrate(ctx, d); err != nil {
		return fmt.Errorf("migrating the database: %w", err)
	}
	slog.Info("the database schema is up to date")
	return nil
}

// refuseNewer stops on data a newer Grodt migrated, which this binary does not know: it would ignore migrations it
// does not have and run on a schema it does not understand.
func refuseNewer(ctx context.Context, d *db.DB) error {
	newer, err := db.Newer(ctx, d)
	if err != nil {
		return err
	}
	if len(newer) == 0 {
		return nil
	}
	return fmt.Errorf("this data was migrated by a newer Grodt, whose newest migration is %s, which this Grodt (%s) does not have: run that version or later, or restore the backup taken before the update", newer[len(newer)-1], version)
}

// open opens the database in DATA_DIR.
func open() (*db.DB, error) {
	return db.Open(context.Background(), dataFolder())
}

// openForCommand opens the database in DATA_DIR for a short command: a new folder is migrated first, under the
// folder's lock, and data an older or a newer Grodt made is refused; otherwise the command goes on beside a running server.
func openForCommand() (*db.DB, error) {
	ctx := context.Background()
	d, err := open()
	if err != nil {
		return nil, err
	}
	if err := refuseNewer(ctx, d); err != nil {
		d.Close()
		return nil, err
	}
	applied, missing, err := db.Missing(ctx, d)
	if err != nil {
		d.Close()
		return nil, err
	}
	if len(missing) == 0 {
		return d, nil
	}
	if applied {
		d.Close()
		return nil, errors.New("this data was made by an older Grodt: run grodt migrate first")
	}
	release, err := db.LockDir(dataFolder())
	if err != nil {
		d.Close()
		if errors.Is(err, db.ErrLocked) {
			return nil, errors.New("a Grodt server is running on this data: stop the server first")
		}
		return nil, err
	}
	defer release()
	if err := db.Migrate(ctx, d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// nowClock is the clock serve and demo read: GRODT_TEST_NOW (RFC 3339) when set, else the real clock. Only tests set
// it.
func nowClock() (func() time.Time, error) {
	if v := os.Getenv("GRODT_TEST_NOW"); v != "" {
		now, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return nil, fmt.Errorf("GRODT_TEST_NOW: %w", err)
		}
		return func() time.Time { return now }, nil
	}
	return time.Now, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
