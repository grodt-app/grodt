// Package strict is the strict JSON decoder of Grodt: of the core's API requests and of plugin manifests, so that the
// build tool (cmd/grodt-plugin) refuses a manifest with the core's own message.
package strict

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Optional is a request field that can be left out, null, or a value, for a value that can be removed: Set says
// whether the key was sent, and Value is nil for null. A pointer field cannot tell the first two apart.
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (Optional[T]) optional() {}

// optionalType is implemented by every Optional.
var optionalType = reflect.TypeFor[interface{ optional() }]()

// IsOptional says whether t is an Optional, a key that may be left out.
func IsOptional(t reflect.Type) bool { return t.Implements(optionalType) }

// unions are the interface types registered with Union, each with its variants by name. Written only by Union, from
// init functions, so read without a lock.
var unions = map[reflect.Type]map[string]reflect.Type{}

// Union registers the interface type U as a union of the struct types of variants' values, by name. In JSON, a U is an
// object whose key "type" holds the name of its variant, beside that variant's own keys, in any order; Decode reads
// it into a value of that variant, as strictly as any struct, and refuses a missing or unknown "type". Encoding is the
// variants' own: each must write its "type" (with a MarshalJSON method). Call it from an init function.
func Union[U any](variants map[string]U) {
	t := reflect.TypeFor[U]()
	if t.Kind() != reflect.Interface {
		panic(fmt.Sprintf("strict.Union: %s is not an interface", t))
	}
	m := map[string]reflect.Type{}
	for name, v := range variants {
		vt := reflect.TypeOf(v)
		if vt == nil || vt.Kind() != reflect.Struct {
			panic(fmt.Sprintf("strict.Union: the variant %s of %s is not a struct", name, t))
		}
		m[name] = vt
	}
	unions[t] = m
}

// Variants returns the variants of the union t by name, or nil when t is not a union registered with Union.
func Variants(t reflect.Type) map[string]reflect.Type { return unions[t] }

// DecodeError is a request value that does not match its type. Path names it, such as "price.amount" or "tags.0".
type DecodeError struct {
	Path    string
	Message string
}

func (e *DecodeError) Error() string {
	if e.Path == "" {
		return "the body " + e.Message
	}
	return e.Path + ": " + e.Message
}

// Decode reads one JSON object from r into v, a pointer to a request struct. Unlike encoding/json (which matches
// keys without regard to case) it refuses unknown, wrongly cased and repeated keys, a missing key
// or null for a field that is not a pointer, a JSON number where a decimal string is expected, a decimal with more
// than 20 digits before its point or more than 8 decimals, and anything after the object. A missing key for a pointer
// field decodes as nil, as null does,
// so that a new optional request field does not break older clients (api.md, Versioning); so does a map's. The
// supported field types are string, bool, the int types, decimal.Decimal, structs, slices, maps with string keys,
// unions (see Union), pointers to them and Optional of them; any other panics. v may also point to a union, for a
// body that is one of its variants.
func Decode(r io.Reader, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.Elem().Kind() != reflect.Struct && unions[rv.Elem().Type()] == nil {
		panic(fmt.Sprintf("strict.Decode needs a pointer to a struct or a union, not %T", v))
	}
	d := json.NewDecoder(r)
	d.UseNumber()
	if err := decode(d, rv.Elem(), ""); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("the body must hold one JSON object and nothing after it")
	}
	return nil
}

var (
	decimalType    = reflect.TypeFor[decimal.Decimal]()
	decimalPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
)

func decode(d *json.Decoder, v reflect.Value, path string) error {
	if v.Type().Implements(optionalType) {
		v.Field(0).SetBool(true)
		return decode(d, v.Field(1), path)
	}
	if variants := unions[v.Type()]; variants != nil {
		return decodeUnion(d, v, path, variants)
	}
	tok, err := d.Token()
	if err != nil {
		return fmt.Errorf("the body is not valid JSON: %w", err)
	}
	if v.Kind() == reflect.Pointer {
		if tok == nil {
			v.SetZero()
			return nil
		}
		v.Set(reflect.New(v.Type().Elem()))
		v = v.Elem()
	} else if tok == nil && v.Kind() == reflect.Map {
		v.SetZero()
		return nil
	} else if tok == nil {
		return fail(path, "must not be null")
	}

	if v.Type() == decimalType {
		s, ok := tok.(string)
		if !ok || !decimalPattern.MatchString(s) {
			return fail(path, `must be a decimal string, such as "12.50"`)
		}
		if digits, _, _ := strings.Cut(strings.TrimPrefix(s, "-"), "."); len(digits) > 20 {
			return fail(path, "must have at most 20 digits before the decimal point")
		}
		if _, decimals, _ := strings.Cut(s, "."); len(decimals) > 8 {
			return fail(path, "must have at most 8 decimals")
		}
		v.Set(reflect.ValueOf(decimal.RequireFromString(s)))
		return nil
	}

	switch v.Kind() {
	case reflect.String:
		s, ok := tok.(string)
		if !ok {
			return fail(path, "must be a string")
		}
		v.SetString(s)
	case reflect.Bool:
		b, ok := tok.(bool)
		if !ok {
			return fail(path, "must be true or false")
		}
		v.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := tok.(json.Number)
		i, err := strconv.ParseInt(string(n), 10, v.Type().Bits())
		if !ok || err != nil {
			return fail(path, "must be a whole number")
		}
		v.SetInt(i)
	case reflect.Slice:
		if tok != json.Delim('[') {
			return fail(path, "must be a list")
		}
		v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		for i := 0; d.More(); i++ {
			item := reflect.New(v.Type().Elem()).Elem()
			if err := decode(d, item, join(path, strconv.Itoa(i))); err != nil {
				return err
			}
			v.Set(reflect.Append(v, item))
		}
		_, err := d.Token() // ]
		return err
	case reflect.Map:
		if tok != json.Delim('{') || v.Type().Key().Kind() != reflect.String {
			return fail(path, "must be an object")
		}
		v.Set(reflect.MakeMap(v.Type()))
		for d.More() {
			tok, err := d.Token()
			if err != nil {
				return fmt.Errorf("the body is not valid JSON: %w", err)
			}
			key := reflect.ValueOf(tok.(string)).Convert(v.Type().Key())
			p := join(path, tok.(string))
			if v.MapIndex(key).IsValid() {
				return fail(p, "is given twice")
			}
			item := reflect.New(v.Type().Elem()).Elem()
			if err := decode(d, item, p); err != nil {
				return err
			}
			v.SetMapIndex(key, item)
		}
		_, err := d.Token() // }
		return err
	case reflect.Struct:
		if tok != json.Delim('{') {
			return fail(path, "must be an object")
		}
		return decodeObject(d, v, path, "")
	default:
		panic(fmt.Sprintf("strict.Decode: %s has unsupported type %s", path, v.Type()))
	}
	return nil
}

// decodeUnion decodes the next value of d into v, of a union type with variants: an object whose key "type" names
// its variant, whose other keys are that variant's.
func decodeUnion(d *json.Decoder, v reflect.Value, path string, variants map[string]reflect.Type) error {
	var raw json.RawMessage
	if err := d.Decode(&raw); err != nil {
		return fmt.Errorf("the body is not valid JSON: %w", err)
	}
	switch {
	case string(raw) == "null":
		return fail(path, "must not be null")
	case raw[0] != '{':
		return fail(path, "must be an object")
	}
	// First the type, wherever it is among the keys.
	var name *string
	o := json.NewDecoder(bytes.NewReader(raw))
	o.Token() // {
	for o.More() {
		key, _ := o.Token()
		if key != "type" {
			o.Decode(new(json.RawMessage))
			continue
		}
		if name != nil {
			return fail(join(path, "type"), "is given twice")
		}
		tok, _ := o.Token()
		s, ok := tok.(string)
		if !ok {
			return fail(join(path, "type"), "must be a string")
		}
		name = &s
	}
	if name == nil {
		return fail(join(path, "type"), "is required")
	}
	t, ok := variants[*name]
	if !ok {
		names := slices.Sorted(maps.Keys(variants))
		for i := range names {
			names[i] = strconv.Quote(names[i])
		}
		return fail(join(path, "type"), "must be one of "+strings.Join(names, ", "))
	}
	item := reflect.New(t).Elem()
	o = json.NewDecoder(bytes.NewReader(raw))
	o.UseNumber()
	o.Token() // {
	if err := decodeObject(o, item, path, "type"); err != nil {
		return err
	}
	v.Set(item)
	return nil
}

// decodeObject decodes the keys of an object, whose { d has read, into the struct v. A key tag, unless "", is skipped:
// a union's "type".
func decodeObject(d *json.Decoder, v reflect.Value, path, tag string) error {
	t := v.Type()
	fields := map[string]int{}
	for i := range t.NumField() {
		fields[JSONName(t.Field(i))] = i
	}
	seen := map[string]bool{}
	for d.More() {
		tok, err := d.Token()
		if err != nil {
			return fmt.Errorf("the body is not valid JSON: %w", err)
		}
		key := tok.(string) // inside an object, encoding/json only returns string keys here
		p := join(path, key)
		if key == tag && tag != "" { // read, and checked once, by decodeUnion
			if err := d.Decode(new(json.RawMessage)); err != nil {
				return err
			}
			continue
		}
		i, ok := fields[key]
		if !ok {
			for name := range fields {
				if strings.EqualFold(name, key) {
					return fail(p, fmt.Sprintf("is not a field; did you mean %q? Names are case-sensitive", name))
				}
			}
			return fail(p, "is not a field")
		}
		if seen[key] {
			return fail(p, "is given twice")
		}
		seen[key] = true
		if err := decode(d, v.Field(i), p); err != nil {
			return err
		}
	}
	if _, err := d.Token(); err != nil { // }
		return err
	}
	for i := range t.NumField() {
		if name := JSONName(t.Field(i)); seen[name] {
			continue
		} else if k := t.Field(i).Type.Kind(); k == reflect.Pointer || k == reflect.Map || t.Field(i).Type.Implements(optionalType) {
			v.Field(i).SetZero()
		} else {
			return fail(join(path, name), "is required")
		}
	}
	return nil
}

// JSONName is the field's name in JSON, from its json tag, which every field must have.
func JSONName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" || name == "-" {
		panic(fmt.Sprintf("strict: field %s needs a json tag with its name", f.Name))
	}
	return name
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func fail(path, message string) error { return &DecodeError{Path: path, Message: message} }
