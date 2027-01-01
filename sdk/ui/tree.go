package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/internal/rules"
)

// ReadTree is a view as read: its nodes, each node and every nested node a sdk.Node whose Props hold canonical
// Go values by kind (words → sdk.Words, a target → sdk.Target, and so on).
type ReadTree struct {
	Nodes []sdk.Node `json:"nodes"`
}

// Walk calls visit for every prop of every node of t, at any depth (into node, nodes, item and items props by
// their shape), props in sorted key order, each prop's path (such as "nodes.0.props.items.1.title") before
// descending into it. Visit's error stops the walk.
func Walk(t *ReadTree, visit func(path string, ps PropSpec, v any) error) error {
	if t == nil {
		return nil
	}
	var walkNode func(path string, node sdk.Node) error
	var walkValue func(path string, ps PropSpec, v any) error
	walkValue = func(path string, ps PropSpec, v any) error {
		switch ps.Kind {
		case "node":
			if node, ok := v.(sdk.Node); ok {
				return walkNode(path, node)
			}
		case "nodes":
			if nodes, ok := v.([]sdk.Node); ok {
				for i, node := range nodes {
					if err := walkNode(join(path, strconv.Itoa(i)), node); err != nil {
						return err
					}
				}
			}
		case "item":
			if item, ok := v.(map[string]any); ok {
				for _, key := range slices.Sorted(maps.Keys(item)) {
					shape, ok := ps.Shape[key]
					if !ok {
						continue
					}
					p := join(path, key)
					if err := visit(p, shape, item[key]); err != nil {
						return err
					}
					if err := walkValue(p, shape, item[key]); err != nil {
						return err
					}
				}
			}
		case "items":
			if items, ok := v.([]map[string]any); ok {
				for i, item := range items {
					for _, key := range slices.Sorted(maps.Keys(item)) {
						shape, ok := ps.Shape[key]
						if !ok {
							continue
						}
						p := join(join(path, strconv.Itoa(i)), key)
						if err := visit(p, shape, item[key]); err != nil {
							return err
						}
						if err := walkValue(p, shape, item[key]); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	}
	walkNode = func(path string, node sdk.Node) error {
		spec, ok := Component(node.Type)
		if !ok {
			return nil
		}
		for _, name := range slices.Sorted(maps.Keys(node.Props)) {
			ps, ok := spec.Props[name]
			if !ok {
				continue
			}
			p := join(path, "props", name)
			if err := visit(p, ps, node.Props[name]); err != nil {
				return err
			}
			if err := walkValue(p, ps, node.Props[name]); err != nil {
				return err
			}
		}
		return nil
	}
	for i, node := range t.Nodes {
		if err := walkNode(join("nodes", strconv.Itoa(i)), node); err != nil {
			return err
		}
	}
	return nil
}

// ReadView reads b, a view as a plugin returned it, strictly against the schema: the top level is exactly
// {"nodes": […]}, each node exactly {"type": …, "props": …}. It returns the tree, or the first thing wrong
// with it, as a *strict.DecodeError naming the key.
func ReadView(b []byte) (*ReadTree, error) {
	root, err := parseJSON(b)
	if err != nil {
		return nil, err
	}
	obj, ok := root.(jobject)
	if !ok {
		return nil, fail("", "must be an object")
	}
	var raw jarray
	seenNodes := false
	seen := map[string]bool{}
	for _, pair := range obj {
		if seen[pair.key] {
			return nil, fail(pair.key, "is given twice")
		}
		seen[pair.key] = true
		if pair.key != "nodes" {
			return nil, fail(pair.key, "is not a field")
		}
		arr, ok := pair.val.(jarray)
		if !ok {
			return nil, fail("nodes", "must be a list of nodes")
		}
		raw, seenNodes = arr, true
	}
	if !seenNodes {
		return nil, fail("nodes", "is required")
	}
	tree := &ReadTree{Nodes: make([]sdk.Node, 0, len(raw))}
	fields := map[string]bool{}
	for i, elem := range raw {
		node, err := readNode(join("nodes", strconv.Itoa(i)), elem, nodeCtx{top: true, first: i == 0, fields: fields})
		if err != nil {
			return nil, err
		}
		tree.Nodes = append(tree.Nodes, node)
	}
	return tree, nil
}

// nodeCtx is where a node sits in the tree: whether it is a top-level node, the first of them, whether a Form is
// above it, and the field names of the whole view, shared by every node.
type nodeCtx struct {
	top    bool
	first  bool
	inForm bool
	fields map[string]bool
}

func readNode(path string, v any, ctx nodeCtx) (sdk.Node, error) {
	obj, ok := v.(jobject)
	if !ok {
		return sdk.Node{}, fail(path, "must be a node")
	}
	var typ *string
	var props jobject
	seen := map[string]bool{}
	for _, pair := range obj {
		p := join(path, pair.key)
		if seen[pair.key] {
			return sdk.Node{}, fail(p, "is given twice")
		}
		seen[pair.key] = true
		switch pair.key {
		case "type":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Node{}, fail(p, "must be a string")
			}
			typ = &s
		case "props":
			propsObj, ok := pair.val.(jobject)
			if !ok {
				return sdk.Node{}, fail(p, "must be an object")
			}
			props = propsObj
		default:
			return sdk.Node{}, fail(p, "is not a field")
		}
	}
	if typ == nil {
		return sdk.Node{}, fail(join(path, "type"), "is required")
	}
	spec, ok := schemaComponents[*typ]
	if !ok {
		return sdk.Node{}, fail(join(path, "type"), fmt.Sprintf("unknown component %q", *typ))
	}
	if *typ == "PageHeader" && !(ctx.top && ctx.first) {
		return sdk.Node{}, fail(path, "must be the first node of the view")
	}
	if spec.Field != "" && !ctx.inForm {
		return sdk.Node{}, fail(path, "must be inside a Form")
	}
	child := nodeCtx{fields: ctx.fields, inForm: ctx.inForm}
	if *typ == "Form" {
		child.inForm = true
	}
	canonical := map[string]any{}
	seenProps := map[string]bool{}
	for _, pair := range props {
		p := join(path, "props", pair.key)
		if seenProps[pair.key] {
			return sdk.Node{}, fail(p, "is given twice")
		}
		seenProps[pair.key] = true
		ps, ok := spec.Props[pair.key]
		if !ok {
			return sdk.Node{}, fail(p, fmt.Sprintf("is not a prop of %s", *typ))
		}
		val, err := readKind(p, ps, pair.val, child, *typ, pair.key)
		if err != nil {
			return sdk.Node{}, err
		}
		canonical[pair.key] = val
	}
	for _, key := range slices.Sorted(maps.Keys(spec.Props)) {
		if spec.Props[key].Required && !seenProps[key] {
			return sdk.Node{}, fail(join(path, "props", key), "is required")
		}
	}
	if spec.Field != "" {
		name := canonical["name"].(string)
		at := join(path, "props", "name")
		switch {
		case !rules.Key.MatchString(name):
			return sdk.Node{}, fail(at, fieldRule)
		case spec.Field == "account" && !AccountName(name):
			return sdk.Node{}, fail(at, `must be "accountId" or end in "AccountId"`)
		case spec.Field == "portfolio" && !PortfolioName(name):
			return sdk.Node{}, fail(at, `must be "portfolioId" or end in "PortfolioId"`)
		case spec.Field != "account" && AccountName(name):
			return sdk.Node{}, fail(at, `is an account field's name: "accountId" or one ending in "AccountId"`)
		case spec.Field != "portfolio" && PortfolioName(name):
			return sdk.Node{}, fail(at, `is a portfolio field's name: "portfolioId" or one ending in "PortfolioId"`)
		}
		if ctx.fields[name] {
			return sdk.Node{}, fail(at, "must not be the name of another field of the view")
		}
		if len(ctx.fields) >= sdk.MaxParams {
			return sdk.Node{}, fail(at, fmt.Sprintf("must make the view's fields at most %d, not %d", sdk.MaxParams, len(ctx.fields)+1))
		}
		if err := checkFieldStartingValues(path, spec, canonical); err != nil {
			return sdk.Node{}, err
		}
		ctx.fields[name] = true
	}
	return sdk.Node{Type: *typ, Props: canonical}, nil
}

// checkFieldStartingValues checks a field's starting values against the request caps and its kind: its string
// props (defaultValue, value, max) and every option value at most sdk.MaxParam characters; a date's
// defaultValue and max dates; a decimal's defaultValue a decimal; a select's defaultValue or value one of its
// options.
func checkFieldStartingValues(path string, spec ComponentSpec, canonical map[string]any) error {
	at := func(name string) string { return join(path, "props", name) }
	for _, propName := range []string{"defaultValue", "value", "max"} {
		s, ok := canonical[propName].(string)
		if !ok {
			continue
		}
		if utf8.RuneCountInString(s) > sdk.MaxParam {
			return fail(at(propName), fmt.Sprintf("must be at most %d characters", sdk.MaxParam))
		}
	}
	if options, ok := canonical["options"].([]sdk.Option); ok {
		for i, opt := range options {
			if utf8.RuneCountInString(opt.Value) > sdk.MaxParam {
				return fail(join(path, "props", "options", strconv.Itoa(i), "value"), fmt.Sprintf("must be at most %d characters", sdk.MaxParam))
			}
		}
	}
	stringProp := func(name string) (string, bool) {
		s, ok := canonical[name].(string)
		return s, ok
	}
	switch spec.Field {
	case "date":
		for _, propName := range []string{"defaultValue", "max"} {
			if s, ok := stringProp(propName); ok {
				if _, err := time.Parse(time.DateOnly, s); err != nil {
					return fail(at(propName), "must be a date, YYYY-MM-DD")
				}
			}
		}
	case "decimal":
		if s, ok := stringProp("defaultValue"); ok && !decimalPattern.MatchString(s) {
			return fail(at("defaultValue"), "must be a decimal, such as 1234.5")
		}
	case "select":
		options, _ := canonical["options"].([]sdk.Option)
		for _, propName := range []string{"defaultValue", "value"} {
			s, ok := stringProp(propName)
			if !ok {
				continue
			}
			found := false
			for _, opt := range options {
				if opt.Value == s {
					found = true
					break
				}
			}
			if !found {
				return fail(at(propName), "must be the value of one of the options")
			}
		}
	}
	return nil
}

func readKind(path string, ps PropSpec, v any, ctx nodeCtx, owner, propName string) (any, error) {
	switch ps.Kind {
	case "words":
		arr, ok := v.(jarray)
		if !ok || len(arr) == 0 {
			return nil, fail(path, "must be words: a list of at least one value")
		}
		words := make(sdk.Words, 0, len(arr))
		for i, elem := range arr {
			val, err := readWord(join(path, strconv.Itoa(i)), elem)
			if err != nil {
				return nil, err
			}
			words = append(words, val)
		}
		return words, nil
	case "string":
		s, ok := v.(string)
		if !ok {
			return nil, fail(path, "must be a string")
		}
		return s, nil
	case "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, fail(path, "must be true or false")
		}
		return b, nil
	case "number":
		n, ok := wholeNumber(v)
		if !ok {
			return nil, fail(path, "must be a whole number")
		}
		return n, nil
	case "icon":
		s, ok := v.(string)
		if !ok || !schemaIcons[s] {
			return nil, fail(path, "must be an icon of Grodt's")
		}
		return s, nil
	case "enum":
		return readEnum(path, ps, v)
	case "node":
		if _, ok := v.(jobject); !ok {
			return nil, fail(path, "must be a node")
		}
		return readNode(path, v, ctx)
	case "nodes":
		arr, ok := v.(jarray)
		if !ok {
			return nil, fail(path, "must be a list of nodes")
		}
		nodes := make([]sdk.Node, 0, len(arr))
		for i, elem := range arr {
			node, err := readNode(join(path, strconv.Itoa(i)), elem, ctx)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		}
		return nodes, nil
	case "target":
		return readTarget(path, v)
	case "options":
		return readOptions(path, v)
	case "item":
		obj, ok := v.(jobject)
		if !ok {
			return nil, fail(path, "must be an object")
		}
		return readShape(path, ps.Shape, obj, ctx, fmt.Sprintf("is not a key of %s's %s", owner, propName), owner, propName)
	case "items":
		arr, ok := v.(jarray)
		if !ok {
			return nil, fail(path, "must be a list of objects")
		}
		items := make([]map[string]any, 0, len(arr))
		for i, elem := range arr {
			obj, ok := elem.(jobject)
			if !ok {
				return nil, fail(join(path, strconv.Itoa(i)), "must be an object")
			}
			item, err := readShape(join(path, strconv.Itoa(i)), ps.Shape, obj, ctx,
				fmt.Sprintf("is not a key of %s's %s", owner, propName), owner, propName)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	}
	return nil, fail(path, fmt.Sprintf("is not a kind Grodt knows: %q", ps.Kind))
}

func readEnum(path string, ps PropSpec, v any) (any, error) {
	if len(ps.Values) > 0 {
		if _, numeric := ps.Values[0].(float64); numeric {
			n, ok := wholeNumber(v)
			if ok {
				for _, val := range ps.Values {
					if f, isFloat := val.(float64); isFloat && int(f) == n {
						return n, nil
					}
				}
			}
			return nil, fail(path, enumMessage(ps))
		}
	}
	s, ok := v.(string)
	if ok {
		for _, val := range ps.Values {
			if str, isString := val.(string); isString && str == s {
				return s, nil
			}
		}
	}
	return nil, fail(path, enumMessage(ps))
}

func enumMessage(ps PropSpec) string {
	parts := make([]string, len(ps.Values))
	for i, val := range ps.Values {
		b, _ := json.Marshal(val)
		parts[i] = string(b)
	}
	return "must be one of " + strings.Join(parts, ", ")
}

func wholeNumber(v any) (int, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(string(num), 10, 64)
	if err != nil {
		return 0, false
	}
	return int(n), true
}

func readShape(path string, shape map[string]PropSpec, obj jobject, ctx nodeCtx, unknown, owner, propName string) (map[string]any, error) {
	canonical := map[string]any{}
	seen := map[string]bool{}
	for _, pair := range obj {
		p := join(path, pair.key)
		if seen[pair.key] {
			return nil, fail(p, "is given twice")
		}
		seen[pair.key] = true
		ps, ok := shape[pair.key]
		if !ok {
			return nil, fail(p, unknown)
		}
		val, err := readKind(p, ps, pair.val, ctx, owner, propName)
		if err != nil {
			return nil, err
		}
		canonical[pair.key] = val
	}
	for _, key := range slices.Sorted(maps.Keys(shape)) {
		if shape[key].Required && !seen[key] {
			return nil, fail(join(path, key), "is required")
		}
	}
	return canonical, nil
}

func readTarget(path string, v any) (sdk.Target, error) {
	obj, ok := v.(jobject)
	if !ok {
		return sdk.Target{}, fail(path, "must be a target")
	}
	var t sdk.Target
	var confirmation *sdk.Confirmation
	seen := map[string]bool{}
	for _, pair := range obj {
		p := join(path, pair.key)
		if seen[pair.key] {
			return sdk.Target{}, fail(p, "is given twice")
		}
		seen[pair.key] = true
		switch pair.key {
		case "view", "action", "params", "sheet", "confirm":
			if pair.val == nil {
				continue
			}
		default:
			return sdk.Target{}, fail(p, "is not a field")
		}
		switch pair.key {
		case "view":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Target{}, fail(p, "must be a string")
			}
			t.View = &s
		case "action":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Target{}, fail(p, "must be a string")
			}
			t.Action = &s
		case "sheet":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Target{}, fail(p, "must be a string")
			}
			t.Sheet = &s
		case "params":
			paramsObj, ok := pair.val.(jobject)
			if !ok {
				return sdk.Target{}, fail(p, "must be an object")
			}
			params := map[string]string{}
			seenParams := map[string]bool{}
			for _, pp := range paramsObj {
				ppPath := join(p, pp.key)
				if seenParams[pp.key] {
					return sdk.Target{}, fail(ppPath, "is given twice")
				}
				seenParams[pp.key] = true
				s, ok := pp.val.(string)
				if !ok {
					return sdk.Target{}, fail(ppPath, "must be a string")
				}
				params[pp.key] = s
			}
			t.Params = params
		case "confirm":
			confObj, ok := pair.val.(jobject)
			if !ok {
				return sdk.Target{}, fail(p, "must be an object")
			}
			conf := sdk.Confirmation{}
			seenConf := map[string]bool{}
			for _, cp := range confObj {
				cpPath := join(p, cp.key)
				if seenConf[cp.key] {
					return sdk.Target{}, fail(cpPath, "is given twice")
				}
				seenConf[cp.key] = true
				s, ok := cp.val.(string)
				switch cp.key {
				case "title", "line", "label":
					if !ok {
						return sdk.Target{}, fail(cpPath, "must be a string")
					}
				default:
					return sdk.Target{}, fail(cpPath, "is not a field")
				}
				switch cp.key {
				case "title":
					conf.Title = s
				case "line":
					conf.Line = s
				case "label":
					conf.Label = s
				}
			}
			confirmation = &conf
		}
	}
	switch {
	case (t.View == nil) == (t.Action == nil):
		return sdk.Target{}, fail(path, `must hold exactly one of "view" or "action"`)
	case t.View != nil && !rules.Name.MatchString(*t.View):
		return sdk.Target{}, fail(join(path, "view"), NameRule)
	case t.Action != nil && !rules.Name.MatchString(*t.Action):
		return sdk.Target{}, fail(join(path, "action"), NameRule)
	}
	if err := CheckParams(join(path, "params"), t.Params); err != nil {
		return sdk.Target{}, err
	}
	if t.Sheet != nil {
		if t.Action != nil {
			return sdk.Target{}, fail(join(path, "sheet"), "must be on a view target, not an action")
		}
		if *t.Sheet == "" {
			return sdk.Target{}, fail(join(path, "sheet"), "is required")
		}
	}
	if confirmation != nil {
		if t.View != nil {
			return sdk.Target{}, fail(join(path, "confirm"), "must be on an action target, not a view")
		}
		if confirmation.Title == "" {
			return sdk.Target{}, fail(join(path, "confirm", "title"), "is required")
		}
		if confirmation.Label == "" {
			return sdk.Target{}, fail(join(path, "confirm", "label"), "is required")
		}
		t.Confirmation = confirmation
	}
	return t, nil
}

func readOptions(path string, v any) ([]sdk.Option, error) {
	arr, ok := v.(jarray)
	if !ok {
		return nil, fail(path, "must be a list of options")
	}
	if len(arr) == 0 {
		return nil, fail(path, "must hold at least one option")
	}
	options := make([]sdk.Option, 0, len(arr))
	seenValues := map[string]bool{}
	for i, elem := range arr {
		at := join(path, strconv.Itoa(i))
		obj, ok := elem.(jobject)
		if !ok {
			return nil, fail(at, "must be an object")
		}
		var opt sdk.Option
		var hasValue, hasLabel bool
		seen := map[string]bool{}
		for _, pair := range obj {
			p := join(at, pair.key)
			if seen[pair.key] {
				return nil, fail(p, "is given twice")
			}
			seen[pair.key] = true
			s, ok := pair.val.(string)
			switch pair.key {
			case "value", "label":
				if !ok {
					return nil, fail(p, "must be a string")
				}
			default:
				return nil, fail(p, "is not a field")
			}
			if pair.key == "value" {
				opt.Value, hasValue = s, true
			} else {
				opt.Label, hasLabel = s, true
			}
		}
		if !hasValue {
			return nil, fail(join(at, "value"), "is required")
		}
		if !hasLabel {
			return nil, fail(join(at, "label"), "is required")
		}
		if seenValues[opt.Value] {
			return nil, fail(join(at, "value"), fmt.Sprintf("must not repeat the value %q", opt.Value))
		}
		seenValues[opt.Value] = true
		options = append(options, opt)
	}
	return options, nil
}

var decimalPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func readWord(path string, v any) (sdk.Value, error) {
	obj, ok := v.(jobject)
	if !ok {
		return sdk.Value{}, fail(path, "must be an object")
	}
	var val sdk.Value
	var hasText, hasAmount, hasCurrency, hasDate, hasRatio, hasNumber bool
	seen := map[string]bool{}
	for _, pair := range obj {
		p := join(path, pair.key)
		if seen[pair.key] {
			return sdk.Value{}, fail(p, "is given twice")
		}
		seen[pair.key] = true
		switch pair.key {
		case "text", "amount", "currency", "date", "ratio", "number":
			if pair.val == nil {
				continue
			}
		default:
			return sdk.Value{}, fail(p, "is not a field")
		}
		switch pair.key {
		case "text":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Value{}, fail(p, "must be a string")
			}
			val.Text, hasText = &s, true
		case "currency":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Value{}, fail(p, "must be a string")
			}
			val.Currency, hasCurrency = &s, true
		case "date":
			s, ok := pair.val.(string)
			if !ok {
				return sdk.Value{}, fail(p, "must be a string")
			}
			val.Date, hasDate = &s, true
		case "amount":
			d, err := decimalValue(p, pair.val)
			if err != nil {
				return sdk.Value{}, err
			}
			val.Amount, hasAmount = &d, true
		case "ratio":
			d, err := decimalValue(p, pair.val)
			if err != nil {
				return sdk.Value{}, err
			}
			val.Ratio, hasRatio = &d, true
		case "number":
			d, err := decimalValue(p, pair.val)
			if err != nil {
				return sdk.Value{}, err
			}
			val.Number, hasNumber = &d, true
		}
	}
	set := 0
	for _, isSet := range []bool{hasText, hasAmount || hasCurrency, hasDate, hasRatio, hasNumber} {
		if isSet {
			set++
		}
	}
	if set != 1 {
		return sdk.Value{}, fail(path, `must hold exactly one of "text", "amount" with "currency", "date", "ratio" or "number"`)
	}
	switch {
	case hasText:
		if *val.Text == "" {
			return sdk.Value{}, fail(join(path, "text"), "must not be empty")
		}
	case hasDate:
		if _, err := time.Parse(time.DateOnly, *val.Date); err != nil {
			return sdk.Value{}, fail(join(path, "date"), "must be a date, YYYY-MM-DD")
		}
	case hasRatio, hasNumber:
	case !hasAmount:
		return sdk.Value{}, fail(join(path, "amount"), `is required with "currency"`)
	case !hasCurrency:
		return sdk.Value{}, fail(join(path, "currency"), `is required with "amount"`)
	case !currencyCode.MatchString(*val.Currency):
		return sdk.Value{}, fail(join(path, "currency"), `must be a currency code of three capital letters, such as "HUF"`)
	}
	return val, nil
}

func decimalValue(path string, v any) (decimal.Decimal, error) {
	s, ok := v.(string)
	if !ok || !decimalPattern.MatchString(s) {
		return decimal.Zero, fail(path, `must be a decimal string, such as "12.50"`)
	}
	if digits, _, _ := strings.Cut(strings.TrimPrefix(s, "-"), "."); len(digits) > 20 {
		return decimal.Zero, fail(path, "must have at most 20 digits before the decimal point")
	}
	if _, decimals, _ := strings.Cut(s, "."); len(decimals) > 8 {
		return decimal.Zero, fail(path, "must have at most 8 decimals")
	}
	return decimal.RequireFromString(s), nil
}

// jobject is a JSON object as its pairs in document order, and jarray a JSON array.
type jobject []jpair

type jpair struct {
	key string
	val any
}

type jarray []any

func parseJSON(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, err := parseValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("the body must hold one JSON object and nothing after it")
	}
	return v, nil
}

func parseValue(d *json.Decoder) (any, error) {
	tok, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("the body is not valid JSON: %w", err)
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		return tok, nil
	}
	switch delim {
	case '{':
		obj := jobject{}
		for d.More() {
			keyTok, err := d.Token()
			if err != nil {
				return nil, fmt.Errorf("the body is not valid JSON: %w", err)
			}
			key, _ := keyTok.(string)
			val, err := parseValue(d)
			if err != nil {
				return nil, err
			}
			obj = append(obj, jpair{key: key, val: val})
		}
		if _, err := d.Token(); err != nil {
			return nil, fmt.Errorf("the body is not valid JSON: %w", err)
		}
		return obj, nil
	case '[':
		arr := jarray{}
		for d.More() {
			val, err := parseValue(d)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := d.Token(); err != nil {
			return nil, fmt.Errorf("the body is not valid JSON: %w", err)
		}
		return arr, nil
	}
	return nil, fmt.Errorf("the body is not valid JSON")
}
