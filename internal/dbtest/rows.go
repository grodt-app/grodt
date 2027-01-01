package dbtest

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/db"
)

// PutQuotes stores the price of instrument on each date from from to to (YYYY-MM-DD), every weekday when weekdays, as
// the prices job would: in one transaction that raises its quotesRev.
func PutQuotes(t testing.TB, d *db.DB, instrument, from, to, price string, weekdays bool) {
	t.Helper()
	first, err := time.Parse(time.DateOnly, from)
	if err != nil {
		t.Fatal(err)
	}
	last, err := time.Parse(time.DateOnly, to)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			if weekdays && (day.Weekday() == time.Saturday || day.Weekday() == time.Sunday) {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
				VALUES ($1, $2, $3, 'test.fake', $4)
				ON CONFLICT (instrument_id, date) DO UPDATE SET price = EXCLUDED.price`,
				instrument, day.Format(time.DateOnly), price, time.Now()); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO instrument_prices (instrument_id, rev) VALUES ($1, 1)
			ON CONFLICT (instrument_id) DO UPDATE SET rev = instrument_prices.rev + 1`, instrument)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// PutRates stores rate as the rate of currency against the euro on every weekday from from to to (YYYY-MM-DD), as the
// fx job would: in one transaction that raises its fxRev and records the days fetched.
func PutRates(t testing.TB, d *db.DB, currency, from, to, rate string) {
	t.Helper()
	first, err := time.Parse(time.DateOnly, from)
	if err != nil {
		t.Fatal(err)
	}
	last, err := time.Parse(time.DateOnly, to)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (currency, date, rate) VALUES ($1, $2, $3)
				ON CONFLICT (currency, date) DO UPDATE SET rate = EXCLUDED.rate`,
				currency, day.Format(time.DateOnly), rate); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO fx_currencies (currency, rev, fetched_from, fetched_to) VALUES ($1, 1, $2, $3)
			ON CONFLICT (currency) DO UPDATE SET rev = fx_currencies.rev + 1`, currency, from, to)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// UpdateSession sets the times of the session token in d's database: when it was created and when it was last used,
// each only when given.
func UpdateSession(t testing.TB, d *db.DB, token string, created, used *time.Time) {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	Exec(t, d,
		"UPDATE sessions SET created_at = coalesce($1, created_at), last_used_at = coalesce($2, last_used_at) WHERE token_hash = $3",
		created, used, hash[:])
}

// JobRunCount counts the runs of the job in d's database, of the owner ownerID, or of every owner when it is "".
func JobRunCount(t testing.TB, d *db.DB, job, ownerID string) int {
	t.Helper()
	query, args := "SELECT count(*) FROM job_runs WHERE job_id = $1", []any{job}
	if ownerID != "" {
		query += " AND owner_id = $2"
		args = append(args, ownerID)
	}
	var n int
	if err := d.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
