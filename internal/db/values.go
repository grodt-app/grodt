package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
	"modernc.org/sqlite"
)

// TimeFormat is how every time is stored and read: UTC, to the microsecond, with a Z.
const TimeFormat = "2006-01-02T15:04:05.000000Z"

// convertArgs converts every argument to what the driver stores.
func convertArgs(args []any) []any {
	if len(args) == 0 {
		return nil
	}
	out := make([]any, len(args))
	for i, a := range args {
		out[i] = convertArg(a)
	}
	return out
}

func convertArg(a any) any {
	switch v := a.(type) {
	case time.Time:
		return v.UTC().Format(TimeFormat)
	case *time.Time:
		if v == nil {
			return nil
		}
		return v.UTC().Format(TimeFormat)
	case decimal.Decimal:
		return v.String()
	case *decimal.Decimal:
		if v == nil {
			return nil
		}
		return v.String()
	case uuid.UUID:
		return v.String()
	case *uuid.UUID:
		if v == nil {
			return nil
		}
		return v.String()
	case []string:
		return jsonStringArray(v)
	case []uuid.UUID:
		ss := make([]string, len(v))
		for i, u := range v {
			ss[i] = u.String()
		}
		return jsonStringArray(ss)
	case []decimal.Decimal:
		ss := make([]string, len(v))
		for i, d := range v {
			ss[i] = d.String()
		}
		return jsonStringArray(ss)
	case []time.Time:
		ss := make([]string, len(v))
		for i, t := range v {
			ss[i] = t.UTC().Format(TimeFormat)
		}
		return jsonStringArray(ss)
	case json.RawMessage:
		if len(v) == 0 {
			return nil
		}
		return string(v)
	case bool:
		if v {
			return int64(1)
		}
		return int64(0)
	}
	return a
}

// jsonStringArray makes a JSON array of strings, [] for a nil slice.
func jsonStringArray(ss []string) string {
	if ss == nil {
		return "[]"
	}
	b, err := json.Marshal(ss)
	if err != nil {
		return "[]" // a []string always marshals
	}
	return string(b)
}

// scanDest wraps every Scan destination with the conversion it needs.
func scanDest(dest []any) []any {
	out := make([]any, len(dest))
	for i, d := range dest {
		out[i] = wrapScan(d)
	}
	return out
}

func wrapScan(d any) any {
	switch p := d.(type) {
	case *time.Time:
		return timeDest{p}
	case **time.Time:
		return timePtrDest{p}
	case *decimal.Decimal:
		return decimalDest{p}
	case **decimal.Decimal:
		return decimalPtrDest{p}
	case *[]string:
		return stringsDest{p}
	case *[]uuid.UUID:
		return uuidsDest{p}
	case *json.RawMessage:
		return rawMessageDest{p}
	}
	return d
}

type timeDest struct{ p *time.Time }

func (d timeDest) Scan(src any) error {
	var v Time
	if err := v.Scan(src); err != nil {
		return err
	}
	*d.p = v.Time
	return nil
}

// parseTime reads a time in TimeFormat, or a day as YYYY-MM-DD at midnight UTC.
func parseTime(src any) (time.Time, error) {
	var text string
	switch v := src.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return time.Time{}, fmt.Errorf("cannot scan %T into time.Time", src)
	}
	if len(text) == len("2006-01-02") {
		return time.Parse("2006-01-02", text)
	}
	return time.Parse(TimeFormat, text)
}

type timePtrDest struct{ p **time.Time }

func (d timePtrDest) Scan(src any) error {
	if src == nil {
		*d.p = nil
		return nil
	}
	var t time.Time
	if err := (timeDest{&t}).Scan(src); err != nil {
		return err
	}
	*d.p = &t
	return nil
}

type decimalDest struct{ p *decimal.Decimal }

func (d decimalDest) Scan(src any) error {
	if src == nil {
		return errors.New("cannot scan NULL into decimal.Decimal")
	}
	var v Decimal
	if err := v.Scan(src); err != nil {
		return err
	}
	*d.p = v.Decimal
	return nil
}

type decimalPtrDest struct{ p **decimal.Decimal }

func (d decimalPtrDest) Scan(src any) error {
	if src == nil {
		*d.p = nil
		return nil
	}
	var dec decimal.Decimal
	if err := (decimalDest{&dec}).Scan(src); err != nil {
		return err
	}
	*d.p = &dec
	return nil
}

type stringsDest struct{ p *[]string }

func (d stringsDest) Scan(src any) error {
	text, ok := jsonText(src)
	if !ok {
		if src == nil {
			*d.p = nil
			return nil
		}
		return fmt.Errorf("cannot scan %T into []string", src)
	}
	var out []string
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return err
	}
	*d.p = out
	return nil
}

type uuidsDest struct{ p *[]uuid.UUID }

func (d uuidsDest) Scan(src any) error {
	text, ok := jsonText(src)
	if !ok {
		if src == nil {
			*d.p = nil
			return nil
		}
		return fmt.Errorf("cannot scan %T into []uuid.UUID", src)
	}
	var ss []string
	if err := json.Unmarshal([]byte(text), &ss); err != nil {
		return err
	}
	out := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		u, err := uuid.Parse(s)
		if err != nil {
			return err
		}
		out[i] = u
	}
	*d.p = out
	return nil
}

type rawMessageDest struct{ p *json.RawMessage }

func (d rawMessageDest) Scan(src any) error {
	if src == nil {
		*d.p = nil
		return nil
	}
	switch v := src.(type) {
	case string:
		*d.p = json.RawMessage(v)
	case []byte:
		*d.p = append(json.RawMessage(nil), v...)
	default:
		return fmt.Errorf("cannot scan %T into json.RawMessage", src)
	}
	return nil
}

// jsonText returns the text of a JSON column.
func jsonText(src any) (string, bool) {
	switch v := src.(type) {
	case string:
		return v, true
	case []byte:
		return string(v), true
	}
	return "", false
}

// DecimalText matches the text of a decimal, as shopspring writes it.
var DecimalText = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func init() {
	// Registered once for the whole process, before any connection opens, so that every index compares by value.
	_ = sqlite.RegisterCollationUtf8("decimal", compareDecimal)
}

// compareDecimal compares two texts by value when both are decimals; any other text sorts after every decimal, and
// bytewise among such texts.
func compareDecimal(a, b string) int {
	da, aOK := decimalFromText(a)
	db, bOK := decimalFromText(b)
	switch {
	case aOK && bOK:
		return da.Cmp(db)
	case aOK:
		return -1
	case bOK:
		return 1
	}
	return strings.Compare(a, b)
}

func decimalFromText(s string) (decimal.Decimal, bool) {
	if !DecimalText.MatchString(s) {
		return decimal.Decimal{}, false
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Decimal{}, false
	}
	return d, true
}
