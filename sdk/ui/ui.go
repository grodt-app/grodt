// Package ui reads what a plugin returns for the web app strictly: its views, as a
// tree of component nodes checked against components.json (ReadView, tree.go). The core reads every view with
// it, and a plugin's own tests can check a view with it before the core refuses it; and the results of its
// actions. An error is a *strict.DecodeError, whose Path names the key, such as "nodes.0.props.title".
package ui

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/internal/rules"
	"github.com/grodt-app/grodt/sdk/strict"
)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// NameRule is what the name of a view or an action must match (sdk/internal/rules).
const NameRule = rules.NameRule

// ValidName says whether name may name a view or an action.
func ValidName(name string) bool { return rules.Name.MatchString(name) }

// CheckParams returns what is wrong with params, a view's parameters, at path ("params", or a target's).
func CheckParams(path string, params map[string]string) error {
	if len(params) > sdk.MaxParams {
		return fail(path, fmt.Sprintf("must hold at most %d parameters, not %d", sdk.MaxParams, len(params)))
	}
	for _, key := range slices.Sorted(maps.Keys(params)) {
		switch p := join(path, key); {
		case !rules.Key.MatchString(key):
			return fail(p, "must be a key matching ^[a-z][a-zA-Z0-9]{0,47}$")
		case utf8.RuneCountInString(params[key]) > sdk.MaxParam:
			return fail(p, fmt.Sprintf("must be at most %d characters", sdk.MaxParam))
		}
	}
	return nil
}

// flowKeyPattern is what an action's flow key matches (sdk.ActionRequest): short enough to go into a batch's key.
var flowKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// CheckFlowKey returns what is wrong with key, an action's flow key, nil for none, at the path "flowKey".
func CheckFlowKey(key *string) error {
	if key != nil && !flowKeyPattern.MatchString(*key) {
		return fail("flowKey", "must be 1 to 64 letters, digits, - or _")
	}
	return nil
}

// ReadActionResult reads b, an action's result as a plugin returned it, and returns it, or the first thing wrong with
// it.
func ReadActionResult(b []byte) (sdk.ActionResult, error) {
	var r sdk.ActionResult
	if err := strict.Decode(bytes.NewReader(b), &r); err != nil {
		return nil, err
	}
	switch r := r.(type) {
	case sdk.MessageResult:
		if err := label("text", r.Text, sdk.MaxText); err != nil {
			return nil, err
		}
	case sdk.FieldErrorsResult:
		if len(r.Fields) == 0 {
			return nil, fail("fields", "must name at least one field")
		}
		for _, name := range slices.Sorted(maps.Keys(r.Fields)) {
			if !rules.Key.MatchString(name) {
				return nil, fail(join("fields", name), fieldRule)
			}
			if err := label(join("fields", name), r.Fields[name], sdk.MaxLabel); err != nil {
				return nil, err
			}
		}
	case sdk.ViewResult:
		if !rules.Name.MatchString(r.View) {
			return nil, fail("view", NameRule)
		}
		if err := CheckParams("params", r.Params); err != nil {
			return nil, err
		}
	}
	return r, nil
}

const fieldRule = "must be a field name matching ^[a-z][a-zA-Z0-9]{0,47}$"

// AccountName says whether name is an account field's name: accountId, or a name ending in AccountId. The core
// checks that a value under such a name is the id of one of the user's accounts.
func AccountName(name string) bool {
	return name == "accountId" || strings.HasSuffix(name, "AccountId")
}

// PortfolioName says whether name is a portfolio field's name: portfolioId, or a name ending in PortfolioId. The
// core checks that a value under such a name is the id of one of the user's portfolios.
func PortfolioName(name string) bool {
	return name == "portfolioId" || strings.HasSuffix(name, "PortfolioId")
}

// label checks that s, a text at path, is not empty nor longer than max characters.
func label(path, s string, max int) error {
	switch n := utf8.RuneCountInString(s); {
	case n == 0:
		return fail(path, "must not be empty")
	case max == sdk.MaxLabel:
		if err := rules.Label(s); err != nil {
			return fail(path, err.Error())
		}
	case n > max:
		return fail(path, fmt.Sprintf("must be at most %d characters, not %d", max, n))
	}
	return nil
}

func join(path string, names ...string) string {
	for _, n := range names {
		if path != "" {
			path += "."
		}
		path += n
	}
	return path
}

func fail(path, message string) error { return &strict.DecodeError{Path: path, Message: message} }
