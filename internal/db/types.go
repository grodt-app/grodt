package db

import (
	"database/sql/driver"
	"errors"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// UUID is a uuid.UUID, so that the generated code of sqlc names an id column's type in this package.
type UUID = uuid.UUID

// Time is a time as a column stores it: in TimeFormat, or a day as YYYY-MM-DD at midnight UTC. It is the Go type the
// generated code of sqlc reads and writes a time column with.
type Time struct{ time.Time }

// Scan reads a time in TimeFormat, or a day as YYYY-MM-DD at midnight UTC, and refuses anything else.
func (t *Time) Scan(src any) error {
	v, err := parseTime(src)
	if err != nil {
		return err
	}
	*t = Time{v}
	return nil
}

// Value writes the time in TimeFormat, in UTC.
func (t Time) Value() (driver.Value, error) {
	return t.UTC().Format(TimeFormat), nil
}

// Decimal is a decimal as a column stores it: its text, never a float. It is the Go type the generated code of sqlc
// reads and writes a decimal column with.
type Decimal struct{ decimal.Decimal }

// Scan reads the text of a decimal, and only text: a number is refused, so that a decimal never passes through a
// float.
func (d *Decimal) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return errors.New("decimal column holds a number, not text")
	}
	dec, err := decimal.NewFromString(text)
	if err != nil {
		return err
	}
	*d = Decimal{dec}
	return nil
}

// Value writes the decimal's text.
func (d Decimal) Value() (driver.Value, error) {
	return d.String(), nil
}
