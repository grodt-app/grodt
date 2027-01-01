package imports

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestImportMappingStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	t.Run("put then get round-trips", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		store := NewStore(d, func() time.Time { return now })
		if got, err := store.Get(ctx, dbtest.AdamMain); err != nil || got != nil {
			t.Fatalf("Get before Put = %+v, %v; want nil, nil", got, err)
		}
		want := Mapping{
			Columns: Columns{Date: "Datum", Type: "Typ", Instrument: "ISIN", Quantity: "Stück", Price: "Kurs",
				Amount: "Betrag", Fee: "Gebühr", Currency: "Währung"},
			Types:       map[string]string{"Kauf": "buy", "Wechsel": "exchange"},
			Instruments: map[string]string{"IE00BK5BQT80": dbtest.VWCE.String()},
			DateOrder:   "dmy",
		}
		if err := store.Put(ctx, dbtest.AdamMain, want); err != nil {
			t.Fatal(err)
		}
		got, err := store.Get(ctx, dbtest.AdamMain)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || !reflect.DeepEqual(*got, want) {
			t.Errorf("Get = %+v, want %+v", got, want)
		}
		// A second Put replaces it.
		want.DateOrder = "mdy"
		want.Types = map[string]string{"Buy": "buy"}
		if err := store.Put(ctx, dbtest.AdamMain, want); err != nil {
			t.Fatal(err)
		}
		got, err = store.Get(ctx, dbtest.AdamMain)
		if err != nil || got == nil || !reflect.DeepEqual(*got, want) {
			t.Errorf("Get after second Put = %+v, %v; want %+v", got, err, want)
		}
		if rows := dbtest.Strings(t, d, "SELECT count(*) FROM import_mappings"); rows[0] != "1" {
			t.Errorf("%s mapping rows, want 1", rows[0])
		}
	})
	t.Run("deleting the account removes the mapping", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		store := NewStore(d, func() time.Time { return now })
		if err := store.Put(ctx, dbtest.AdamMain, Mapping{Columns: Columns{Date: "Date", Type: "Type"}, DateOrder: "dmy"}); err != nil {
			t.Fatal(err)
		}
		dbtest.Exec(t, d, "DELETE FROM accounts WHERE id = $1", dbtest.AdamMain)
		got, err := store.Get(ctx, dbtest.AdamMain)
		if err != nil || got != nil {
			t.Errorf("Get after deleting the account = %+v, %v; want nil, nil", got, err)
		}
	})
}
