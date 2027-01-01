package screens

import (
	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/imports"
)

// ImportInput is what Import is built from: the user's formatter, the file read, the mapping used, its field errors
// when it breaks a rule, and its plan.
type ImportInput struct {
	Format        format.Formatter
	Table         imports.Table
	Mapping       api.ImportMapping
	MappingErrors map[string]string
	Plan          imports.Planned
	Saved         bool
}

// Import answers the import preview: the file's headers, its first 5 rows, the mapping used, the type
// values, the instruments no row matched, the settlement, the rows in file order and their counts, formatted in the
// user's locale.
func Import(in ImportInput) api.ImportPreview {
	f := in.Format
	mappingErrors := map[string]string{}
	for field, message := range in.MappingErrors {
		mappingErrors[field] = message
	}
	out := api.ImportPreview{
		Columns:            append([]string(nil), in.Table.Headers...),
		Sample:             make([][]string, 0, min(5, len(in.Table.Rows))),
		Mapping:            in.Mapping,
		MappingErrors:      mappingErrors,
		TypeValues:         imports.TypeValues(in.Table, in.Mapping),
		UnknownInstruments: make([]api.ImportUnknownInstrument, 0, len(in.Plan.UnknownInstruments)),
		Settlement:         in.Plan.Settlement,
		Rows:               make([]api.ImportRow, len(in.Plan.Rows)),
		Counts: api.ImportCounts{
			Ready: in.Plan.Counts.Ready, Duplicates: in.Plan.Counts.Duplicates,
			Ignored: in.Plan.Counts.Ignored, Problems: in.Plan.Counts.Problems,
		},
		Saved: in.Saved,
	}
	for i, row := range in.Table.Rows {
		if i >= 5 {
			break
		}
		out.Sample = append(out.Sample, append([]string(nil), row...))
	}
	for _, u := range in.Plan.UnknownInstruments {
		out.UnknownInstruments = append(out.UnknownInstruments, api.ImportUnknownInstrument{Value: u.Value, Count: u.Count})
	}
	for i, row := range in.Plan.Rows {
		got := api.ImportRow{Line: row.Line, Status: row.Status}
		if row.Date != "" {
			got.Date = new(f.Date(row.Date))
		}
		if row.Type != "" {
			got.Type = new(row.Type)
		}
		if row.InstrumentSymbol != "" {
			got.Instrument = new(row.InstrumentSymbol)
		}
		if (row.Type == "buy" || row.Type == "sell") && row.Quantity != "" {
			if q, err := decimal.NewFromString(row.Quantity); err == nil {
				got.Quantity = new(f.Quantity(q))
			} else {
				got.Quantity = new(row.Quantity)
			}
		}
		got.Amount = amountOf(f, in.Plan, i, row)
		out.Rows[i] = got
	}
	return out
}

// amountOf formats the amount a planned row shows: buy and sell quantity × price + fee; deposit and withdrawal their
// amount; an exchange "out → in" on its out row, nil on the paired in row.
func amountOf(f format.Formatter, plan imports.Planned, index int, row imports.Row) *string {
	switch row.Type {
	case "buy", "sell":
		if row.Quantity == "" || row.Price == "" {
			return nil
		}
		q, errQ := decimal.NewFromString(row.Quantity)
		p, errP := decimal.NewFromString(row.Price)
		if errQ != nil || errP != nil {
			return nil
		}
		fee := decimal.Zero
		if row.Fee != "" {
			if d, err := decimal.NewFromString(row.Fee); err == nil {
				fee = d
			}
		}
		return new(f.Money(q.Mul(p).Add(fee), row.Currency))
	case "deposit", "withdrawal":
		if row.Amount == "" {
			return nil
		}
		amount, err := decimal.NewFromString(row.Amount)
		if err != nil {
			return nil
		}
		return new(f.Money(amount, row.Currency))
	case "exchange":
		if !row.Out || row.Amount == "" || row.PairIndex < 0 || row.PairIndex >= len(plan.Rows) {
			return nil
		}
		other := plan.Rows[row.PairIndex]
		if other.Amount == "" {
			return nil
		}
		outAmount, errOut := decimal.NewFromString(row.Amount)
		inAmount, errIn := decimal.NewFromString(other.Amount)
		if errOut != nil || errIn != nil {
			return nil
		}
		return new(f.Money(outAmount, row.Currency) + " → " + f.Money(inAmount, other.Currency))
	}
	return nil
}
