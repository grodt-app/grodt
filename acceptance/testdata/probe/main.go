// Command probe is the test plugin of the acceptance tests, built by them with the SDK of this repository and
// installed as the plugins probe, prices and market (see plugins_test.go). Its routes show what a plugin process sees.
//
// It serves each market-data provider its manifest declares, with the fixed listings of search below and the fixed
// price series of history. A file search-<provider> in its folder switches that provider's search: "fail" fails,
// "empty" finds nothing. A file history-<provider> switches its Code and History (see history). A file
// splits-<provider> in its folder when the plugin starts makes that provider set Prices instead of History: the same
// quotes, from each split's day on divided by its ratio (as traded), and the splits in the file on or after the day
// asked for, one per line "<date> <new>:<old>", read on each call. A provider with an outside service <provider>-api
// in the manifest takes from its limits before each search and each history, and fails or is throttled when one is
// reached.
//
// It serves each job its manifest declares; a file job-<key> in its folder says what the job's calls do (see job). The
// operations it serves both as routes and to a job's call — storage, batch, positions, held, account-figures,
// paid-in-and-withdrawn and time-zone — are one map, and the job verb call <op> <json body> reaches it as the route of
// that name does (see ledgerOps and job).
//
// It values each instrument kind its manifest declares by a known rule, which a file valuation-<kind> switches (see
// value), and counts the calls (the route valuations). The route instrument creates an instrument through the core.
//
// It serves the views panel and detail (see view), which a file view-<name> switches, and the views and the action
// of its flow in Add transaction (see flow).
//
// It serves each backup destination its manifest declares, storing in the folder of its setting backupDir, which a file
// destination-<id> switches (see backupDestination).
//
// A file misbehave in its folder makes it a bad plugin (see containment_test.go): "garbage" prints a line that is not
// go-plugin's handshake and waits, "api-3" serves plugin API 3 instead of the SDK's, "unregistered-destination"
// registers none of the backup destinations its manifest declares, so that Serve fails. The routes hang, loop,
// long-line, garbage-conn, garbage-out and chatter misbehave in a running plugin.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/go-plugin"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"sigs.k8s.io/yaml"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
	"github.com/grodt-app/grodt/sdk/wire"
)

func main() {
	dir := os.Getenv("GRODT_PLUGIN_DIR")
	// Proof that this process ran, and which: no plugin code may run before the plugin is enabled. Into the file ran
	// that the tests made writable, if any: a plugin cannot write its folder, which the core's user does not own.
	if f, err := os.OpenFile(filepath.Join(dir, "ran"), os.O_WRONLY|os.O_TRUNC, 0); err == nil {
		f.WriteString(strconv.Itoa(os.Getpid()))
		f.Close()
	} else if !os.IsNotExist(err) {
		panic(err)
	}
	misbehave, _ := os.ReadFile(filepath.Join(dir, "misbehave"))
	switch string(misbehave) {
	case "garbage":
		fmt.Println("hello, I am not a plugin")
		select {}
	case "api-3":
		plugin.Serve(&plugin.ServeConfig{HandshakeConfig: plugin.HandshakeConfig{ProtocolVersion: 3,
			MagicCookieKey: wire.Handshake.MagicCookieKey, MagicCookieValue: wire.Handshake.MagicCookieValue}})
		return
	}
	var mu sync.Mutex
	late := "pending"
	var m sdk.Manifest
	if path, err := manifest.Find(dir); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			if js, err := yaml.YAMLToJSON(b); err == nil {
				json.Unmarshal(js, &m)
			}
		}
	}
	sdk.Serve(func(p *sdk.Plugin) {
		for id := range m.MarketDataProviders {
			_, limited := m.Providers[id+"-api"]
			market := sdk.MarketData{
				Search: func(c *sdk.Call, query string) ([]sdk.Candidate, error) { return search(c, dir, id, limited, query) },
				Code: func(_ *sdk.Call, i sdk.Instrument) (string, bool, error) {
					history, _ := mode(dir, "history-"+id)
					return i.Symbol + "." + i.Exchange + "@" + id, i.Exchange != "XXXX" && history != "cannot", nil
				},
			}
			if _, err := os.Stat(filepath.Join(dir, "splits-"+id)); err == nil {
				market.Prices = func(c *sdk.Call, code, from string) (sdk.PriceHistory, error) {
					return prices(c, dir, id, limited, code, from)
				}
			} else {
				market.History = func(c *sdk.Call, code, from string) ([]sdk.Quote, error) {
					return history(c, dir, id, limited, code, from)
				}
			}
			p.MarketData(id, market)
		}
		if string(misbehave) != "unregistered-destination" {
			for id := range m.BackupDestinations {
				p.BackupDestination(id, backupDestination(dir, id))
			}
		}
		// The operations the probe serves both as a route and to a job's call verb (see ledgerOps): one body, one answer.
		ops := ledgerOps()
		ops["storage"] = storage
		for key := range m.Jobs {
			p.Job(key, func(c *sdk.Call, cursor, args json.RawMessage) (sdk.JobResult, error) {
				return job(c, dir, key, cursor, args, ops)
			})
		}
		var valuations struct {
			Calls   int                  `json:"calls"`
			Last    sdk.ValuationRequest `json:"last"`
			Storage []any                `json:"storage"` // the answers of the last call's storage operations
		}
		for kind := range m.InstrumentKinds {
			p.InstrumentKind(kind, func(c *sdk.Call, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
				mu.Lock()
				valuations.Calls++
				valuations.Last = req
				mu.Unlock()
				return value(c, dir, kind, req, func(answers []any) {
					mu.Lock()
					valuations.Storage = answers
					mu.Unlock()
				})
			})
		}
		// The valuation calls of this process so far, the last one's request, and the answers of its storage operations.
		p.Route("valuations", func(*sdk.Call, json.RawMessage) (any, error) {
			mu.Lock()
			defer mu.Unlock()
			return valuations, nil
		})
		// Creates the instrument the body names ({kind, symbol, exchange, currency, name}) through the core, and
		// answers its id.
		p.Route("instrument", func(c *sdk.Call, body json.RawMessage) (any, error) {
			var i struct{ Kind, Symbol, Exchange, Currency, Name string }
			if err := json.Unmarshal(body, &i); err != nil {
				return nil, err
			}
			id, err := c.CreateInstrument(sdk.NewInstrument{Kind: i.Kind, Symbol: i.Symbol, Exchange: i.Exchange,
				Currency: i.Currency, Name: i.Name})
			return map[string]any{"id": id}, err
		})
		// The owner of the call, asked of the core, with the plugin's pid and the body it was sent.
		p.Route("whoami", func(c *sdk.Call, body json.RawMessage) (any, error) {
			owner, err := c.Owner()
			if err != nil {
				return nil, err
			}
			var o *string
			if owner != "" {
				o = &owner
			}
			return map[string]any{"owner": o, "pid": os.Getpid(), "sent": body}, nil
		})
		p.Route("env", func(*sdk.Call, json.RawMessage) (any, error) { return os.Environ(), nil })
		// The value of the setting named by the body, a JSON string, as the core tells it, with the plugin's pid.
		p.Route("setting", func(c *sdk.Call, body json.RawMessage) (any, error) {
			var key string
			if err := json.Unmarshal(body, &key); err != nil {
				return nil, err
			}
			v, err := c.Settings().Get(key)
			return map[string]any{"value": v, "pid": os.Getpid()}, err
		})
		// Takes one request from the limits of the provider named by the body, a JSON string.
		p.Route("take", func(c *sdk.Call, body json.RawMessage) (any, error) {
			var provider string
			if err := json.Unmarshal(body, &provider); err != nil {
				return nil, err
			}
			ok, retryAt, err := c.Limit(provider).Take()
			return map[string]any{"ok": ok, "retryAt": retryAt}, err
		})
		for _, name := range slices.Sorted(maps.Keys(ops)) {
			p.Route(name, ops[name])
		}
		transactionsRoute(p)
		p.Route("panic", func(*sdk.Call, json.RawMessage) (any, error) { panic("the probe panics on purpose") })
		// Fails with an error that wraps a gRPC status Unavailable, as one from an outside service's client may.
		p.Route("unavailable", func(*sdk.Call, json.RawMessage) (any, error) {
			return nil, fmt.Errorf("fetch: %w", status.Error(codes.Unavailable, "the outside service is unreachable"))
		})
		// Panics in a goroutine of its own, which no SDK can recover: the process ends, after the call answered.
		p.Route("crash", func(*sdk.Call, json.RawMessage) (any, error) {
			go func() {
				time.Sleep(100 * time.Millisecond)
				panic("the probe crashes on purpose")
			}()
			return map[string]any{}, nil
		})
		// Stops its own process with SIGSTOP, after the call answered, so that it answers nothing more: the tests may not
		// signal a process of the image's user.
		p.Route("stop", func(*sdk.Call, json.RawMessage) (any, error) {
			go func() {
				time.Sleep(100 * time.Millisecond)
				syscall.Kill(os.Getpid(), syscall.SIGSTOP)
			}()
			return map[string]any{}, nil
		})
		// Asks the core for the owner from a goroutine that outlives the call; late-result says what it got.
		p.Route("late", func(c *sdk.Call, _ json.RawMessage) (any, error) {
			go func() {
				time.Sleep(300 * time.Millisecond)
				_, err := c.Owner()
				mu.Lock()
				defer mu.Unlock()
				late = "no error"
				if err != nil {
					late = err.Error()
				}
			}()
			return map[string]any{}, nil
		})
		p.Route("late-result", func(*sdk.Call, json.RawMessage) (any, error) {
			mu.Lock()
			defer mu.Unlock()
			return late, nil
		})
		// Never answers, ignoring that its call timed out, and uses no CPU.
		p.Route("hang", func(*sdk.Call, json.RawMessage) (any, error) { select {} })
		// Loops for ever, ignoring that its call timed out.
		p.Route("loop", func(*sdk.Call, json.RawMessage) (any, error) {
			for n := 0; ; n++ {
			}
		})
		// Writes a 1 MB line to its raw standard output, fd 1, which go-plugin stops reading after 64 KB, so it
		// blocks until the core kills its process. It writes all of it, as os.File does: a signal that reaches the
		// thread of a blocked write, such as the Go runtime's own preemption signal, ends the write early with what
		// it wrote so far and no error, and the call could answer before the core kills it.
		p.Route("long-line", func(*sdk.Call, json.RawMessage) (any, error) {
			line := []byte(strings.Repeat("x", 1<<20) + "\n")
			for len(line) > 0 {
				n, err := syscall.Write(1, line)
				if errors.Is(err, syscall.EINTR) {
					continue
				}
				if err != nil {
					return nil, err
				}
				line = line[n:]
			}
			return map[string]any{}, nil
		})
		// Answers 17 MiB, more than the core reads (plugins.MaxAnswer).
		p.Route("huge", func(*sdk.Call, json.RawMessage) (any, error) {
			return strings.Repeat("x", 17<<20), nil
		})
		// Writes garbage into every socket of the process: its connections to the core.
		p.Route("garbage-conn", func(*sdk.Call, json.RawMessage) (any, error) {
			for fd := 3; fd < 1024; fd++ {
				var st syscall.Stat_t
				if syscall.Fstat(fd, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFSOCK {
					syscall.Write(fd, []byte("\x00\xffnot HTTP/2 at all\r\n\r\n"))
				}
			}
			return map[string]any{}, nil
		})
		// Writes garbage to its standard output and error, those of go-plugin's streams and the raw fds 1 and 2,
		// including JSON lines that look like go-plugin's logs with values of the wrong type.
		p.Route("garbage-out", func(*sdk.Call, json.RawMessage) (any, error) {
			garbage := []byte("\x00\xff\xfe|1|2|3|\n{\"@message\":1}\n{\"@level\":[]}\n{\"@timestamp\":7}\n" +
				"[ERROR] \xc3\x28\n" + strings.Repeat("y", 100<<10) + "\n")
			os.Stdout.Write(garbage)
			os.Stderr.Write(garbage)
			syscall.Write(2, garbage)
			syscall.Write(1, []byte("\x00\xff|1|2|3|4|5\n{\"@message\":1}\n"))
			return map[string]any{}, nil
		})
		// Writes 1 MB to its standard output and error, which blocks unless the core still drains them.
		p.Route("chatter", func(*sdk.Call, json.RawMessage) (any, error) {
			line := strings.Repeat("z", 1023) + "\n"
			for range 1024 {
				os.Stdout.WriteString(line)
				os.Stderr.WriteString(line)
			}
			return map[string]any{}, nil
		})
		for _, name := range []string{"panel", "detail"} {
			p.View(name, func(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) { return view(c, dir, name, req) })
		}
		flow(p, dir)
	})
}

// mode is the verb and the rest of the first line of the file file in dir, and "", "" without it: how a test switches
// what the probe does, such as "continue 3" in the file job-probe.refresh.
func mode(dir, file string) (verb, rest string) {
	b, _ := os.ReadFile(filepath.Join(dir, file))
	line, _, _ := strings.Cut(string(b), "\n")
	verb, rest, _ = strings.Cut(strings.TrimSpace(line), " ")
	return verb, rest
}

// view is the probe's view name: "panel", its Holding panel, or "detail", which the panel's button opens. Both say
// the parameters they were called with in their Text node, "Params: a=1, b=2" (or "Params: none"). The first line of
// the file view-<name> in dir switches it: "nodes <json list>" answers those nodes as they are written, whatever
// they hold; "none" answers no nodes; "hang" answers a second after the call has timed out; "fail <message>" fails;
// "positions <date>" says the owner's positions of the plugin's kinds on the date, "Positions: PB2030 8: [3 buy/1]
// [5 ]; ...", each with what each of its lots holds then and the lot's key.
func view(c *sdk.Call, dir, name string, req sdk.ViewRequest) (sdk.View, error) {
	verb, rest := mode(dir, "view-"+name)
	switch verb {
	case "nodes":
		var raw []sdk.Node
		if err := json.Unmarshal([]byte(rest), &raw); err != nil {
			return sdk.View{}, err
		}
		v := sdk.View{Nodes: []sdk.Element{}}
		for _, n := range raw {
			v.Nodes = append(v.Nodes, n)
		}
		return v, nil
	case "hang": // a second after the call timed out, so that its own error never comes first
		<-c.Done()
		time.Sleep(time.Second)
		return sdk.View{}, c.Err()
	case "fail":
		return sdk.View{}, errors.New(rest)
	case "none": // no nodes, as a plugin with nothing to show: nil, which the SDK sends as none
		return sdk.View{}, nil
	case "positions":
		positions, err := c.Positions(rest)
		if err != nil {
			return sdk.View{}, err
		}
		var held []string
		for _, p := range positions {
			lots := ""
			for _, l := range p.Lots {
				lots += fmt.Sprintf(" [%s %s]", l.QuantityAt(rest), l.Key)
			}
			held = append(held, fmt.Sprintf("%s %s:%s", p.Symbol, p.Quantity, lots))
		}
		return sdk.View{Nodes: []sdk.Element{textNode(sdk.W("Positions: " + strings.Join(held, "; ")))}}, nil
	}
	var params []string
	for _, k := range slices.Sorted(maps.Keys(req.Params)) {
		params = append(params, k+"="+req.Params[k])
	}
	said := "Params: none"
	if len(params) > 0 {
		said = "Params: " + strings.Join(params, ", ")
	}
	if name == "detail" {
		return sdk.View{Nodes: []sdk.Element{heading("Probe detail"), textNode(sdk.W(said))}}, nil
	}
	up, down := "up", "down"
	return sdk.View{Nodes: []sdk.Element{
		heading("Probe terms"),
		textNode(sdk.W(said)),
		stat("Buy-back today", sdk.MoneyValue(decimal.RequireFromString("1234.5"), "EUR"), &up),
		sdk.Node{Type: "List", Props: map[string]any{"items": []map[string]any{
			rowItem(sdk.DateValue("2026-12-01"), new(sdk.TextValue("Coupon")),
				new(sdk.MoneyValue(decimal.RequireFromString("30"), "EUR")),
				new(sdk.RatioValue(decimal.RequireFromString("0.065"))), &up, nil),
			rowItem(sdk.TextValue("Redemption"), new(sdk.DateValue("2030-01-15")),
				new(sdk.NumberValue(decimal.RequireFromString("1000.50"))), nil, &down,
				new(sdk.ViewTarget("detail", map[string]string{"part": "redemption"}))),
		}}},
		button("Details", sdk.ViewTarget("detail",
			map[string]string{"instrumentId": req.Params["instrumentId"], "part": "terms"})),
	}}, nil
}

// heading is a Heading node at level 3 with text as its children.
func heading(text string) sdk.Node {
	return sdk.Node{Type: "Heading", Props: map[string]any{"level": 3, "children": sdk.W(text)}}
}

// textNode is a Text node with words as its children.
func textNode(words sdk.Words) sdk.Node {
	return sdk.Node{Type: "Text", Props: map[string]any{"children": words}}
}

// stat is an Inline node with label and value between them: a Figure when direction is given, else a strong Text.
func stat(label string, value sdk.Value, direction *string) sdk.Node {
	var x sdk.Node
	if direction == nil {
		x = sdk.Node{Type: "Text", Props: map[string]any{"variant": "body-strong", "children": sdk.Words{value}}}
	} else {
		x = sdk.Node{Type: "Figure", Props: map[string]any{
			"figure": map[string]any{"text": sdk.Words{value}, "direction": *direction}}}
	}
	return sdk.Node{Type: "Inline", Props: map[string]any{"justify": "between",
		"children": []sdk.Node{textNode(sdk.W(label)), x}}}
}

// rowItem is one item of a List: title, and detail, value (with its second value under it, as a strong Text, or
// as Figures when direction is given) and onPress when given.
func rowItem(title sdk.Value, detail, value, second *sdk.Value, direction *string, target *sdk.Target) map[string]any {
	item := map[string]any{"title": sdk.Words{title}}
	if detail != nil {
		item["detail"] = sdk.Words{*detail}
	}
	if value != nil {
		strong := sdk.Node{Type: "Text", Props: map[string]any{
			"inline": true, "variant": "body-strong", "children": sdk.Words{*value}}}
		var v sdk.Node
		if second == nil {
			if direction == nil {
				v = strong
			} else {
				v = sdk.Node{Type: "Figure", Props: map[string]any{
					"figure": map[string]any{"text": sdk.Words{*value}, "direction": *direction}}}
			}
		} else {
			var secondNode sdk.Node
			if direction == nil {
				secondNode = sdk.Node{Type: "Text", Props: map[string]any{
					"inline": true, "variant": "label", "tone": "muted", "children": sdk.Words{*second}}}
			} else {
				secondNode = sdk.Node{Type: "Figure", Props: map[string]any{
					"figure": map[string]any{"text": sdk.Words{*second}, "direction": *direction}, "size": "small"}}
			}
			v = sdk.Node{Type: "Stack", Props: map[string]any{"gap": "hair", "align": "end",
				"children": []sdk.Node{strong, secondNode}}}
		}
		item["value"] = v
	}
	if target != nil {
		item["onPress"] = *target
	}
	return item
}

// button is a secondary Button node with label as its children, pressing to target.
func button(label string, target sdk.Target) sdk.Node {
	return sdk.Node{Type: "Button", Props: map[string]any{"variant": "secondary", "onPress": target, "children": sdk.W(label)}}
}

// listings are what every market-data provider of the probe finds: by ticker or name, without regard to capitals.
// The one quoted in pence is a currency the core does not take, so the core never shows it.
var listings = []sdk.Candidate{
	{Symbol: "ASML", Exchange: "XAMS", Currency: "EUR", Name: "ASML Holding"},
	{Symbol: "ASML", Exchange: "XNAS", Currency: "USD", Name: "ASML Holding (ADR)"},
	{Symbol: "VWCE", Exchange: "XETR", Currency: "EUR", Name: "Vanguard FTSE All-World UCITS ETF"},
	{Symbol: "VUSA", Exchange: "XLON", Currency: "GBp", Name: "Vanguard S&P 500 UCITS ETF"},
	// Written loosely, as a provider may: the core answers it trimmed, the exchange upper-cased.
	{Symbol: " IWDA ", Exchange: "xams", Currency: "EUR", Name: " iShares Core MSCI World "},
}

// search is the search of the market-data provider id of the plugin in dir, as the file search-<id> switches it.
func search(c *sdk.Call, dir, id string, limited bool, query string) ([]sdk.Candidate, error) {
	switch mode, _ := os.ReadFile(filepath.Join(dir, "search-"+id)); strings.TrimSpace(string(mode)) {
	case "fail":
		return nil, fmt.Errorf("%s fails on purpose", id)
	case "empty":
		return nil, nil
	}
	if limited {
		ok, retryAt, err := c.Limit(id + "-api").Take()
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%s reached its limit until %s", id, retryAt.Format(time.RFC3339))
		}
	}
	var found []sdk.Candidate
	q := strings.ToLower(query)
	for _, l := range listings {
		if strings.Contains(strings.ToLower(l.Symbol+" "+l.Name), q) {
			l.Code = l.Symbol + "." + l.Exchange + "@" + id
			found = append(found, l)
		}
	}
	return found, nil
}

// history is the price history of the market-data provider id of the plugin in dir from the day from ("" for all):
// a price for each weekday from 2026-11-02 to 2026-11-13. The file history-<id> switches it: "until <date>" ends the
// series on that day instead, "fail" fails ("fail <prefix>" only for a code that starts with it), "throttle" is throttled for an hour, and "cannot" makes Code answer that
// it cannot serve any instrument. A code the provider's own Code gives is priced 100.12345678 plus the day of the
// month; any other, such as one a user set, 0.5 plus the day of the month.
func history(c *sdk.Call, dir, id string, limited bool, code, from string) ([]sdk.Quote, error) {
	verb, arg := mode(dir, "history-"+id)
	until := "2026-11-13"
	switch verb {
	case "fail":
		if strings.HasPrefix(code, arg) {
			return nil, fmt.Errorf("%s fails on purpose", id)
		}
	case "throttle":
		return nil, sdk.Throttled(time.Now().Add(time.Hour), id+" is throttled on purpose")
	case "until":
		until = arg
	}
	if limited {
		ok, retryAt, err := c.Limit(id + "-api").Take()
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, sdk.Throttled(retryAt, id+"-api's limit is reached")
		}
	}
	base := decimal.RequireFromString("0.5")
	if strings.HasSuffix(code, "@"+id) {
		base = decimal.RequireFromString("100.12345678")
	}
	var quotes []sdk.Quote
	for d := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC); d.Format(time.DateOnly) <= until; d = d.AddDate(0, 0, 1) {
		if day := d.Format(time.DateOnly); day >= from && d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			quotes = append(quotes, sdk.Quote{Date: day, Price: base.Add(decimal.NewFromInt(int64(d.Day())))})
		}
	}
	return quotes, nil
}

// prices is the market-data provider id of the plugin in dir whose folder has splits-<id>: the quotes of history, on
// the scale traded (from each split's day on divided by its new:old ratio), and the splits of the file on or after the
// day from. The file is read on each call; a line is "<date> <new>:<old>".
func prices(c *sdk.Call, dir, id string, limited bool, code, from string) (sdk.PriceHistory, error) {
	b, err := os.ReadFile(filepath.Join(dir, "splits-"+id))
	if err != nil {
		return sdk.PriceHistory{}, err
	}
	var splits []sdk.Split
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		ratio := strings.Split(fields[len(fields)-1], ":")
		if len(fields) != 2 || len(ratio) != 2 {
			return sdk.PriceHistory{}, fmt.Errorf("splits-%s: %q is not a date and a ratio", id, line)
		}
		newUnits, err := decimal.NewFromString(ratio[0])
		if err != nil {
			return sdk.PriceHistory{}, fmt.Errorf("splits-%s: %q: %w", id, line, err)
		}
		oldUnits, err := decimal.NewFromString(ratio[1])
		if err != nil {
			return sdk.PriceHistory{}, fmt.Errorf("splits-%s: %q: %w", id, line, err)
		}
		splits = append(splits, sdk.Split{Date: fields[0], New: newUnits, Old: oldUnits})
	}
	quotes, err := history(c, dir, id, limited, code, from)
	if err != nil {
		return sdk.PriceHistory{}, err
	}
	for i := range quotes {
		num, den := decimal.NewFromInt(1), decimal.NewFromInt(1)
		changed := false
		for _, s := range splits {
			if quotes[i].Date >= s.Date {
				num = num.Mul(s.Old)
				den = den.Mul(s.New)
				changed = true
			}
		}
		if changed {
			quotes[i].Price = quotes[i].Price.Mul(num).DivRound(den, 16)
		}
	}
	reported := []sdk.Split{}
	for _, s := range splits {
		if from == "" || s.Date >= from {
			reported = append(reported, s)
		}
	}
	return sdk.PriceHistory{Quotes: quotes, Splits: reported}, nil
}

// storageRequest is the body of the route storage: an operation of the SDK's Collection and its arguments. A filter's
// op is the name of the SDK's function, such as "gte".
type storageRequest struct {
	Op         string          `json:"op"`
	Collection string          `json:"collection"`
	Key        string          `json:"key"`
	Document   json.RawMessage `json:"document"`
	Where      []struct {
		Field string          `json:"field"`
		Op    string          `json:"op"`
		Value json.RawMessage `json:"value"`
	} `json:"where"`
	OrderBy string `json:"orderBy"`
	Desc    bool   `json:"desc"`
	Limit   int    `json:"limit"`
	Cursor  string `json:"cursor"`
}

// storage is the route storage: it does to the collection what the body's op says, with the SDK, and answers as the
// SDK returned it. "put" answers {}; "get", {found, document}; "delete", {deleted}; "query", {documents: [{key,
// document}], next}; "count", {count}.
func storage(c *sdk.Call, body json.RawMessage) (any, error) {
	var req storageRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	col := c.Collection(req.Collection)
	var where []sdk.Filter
	for _, f := range req.Where {
		filter := map[string]func(string, any) sdk.Filter{"eq": sdk.Eq, "lt": sdk.Lt, "lte": sdk.Lte, "gt": sdk.Gt, "gte": sdk.Gte}[f.Op]
		if filter == nil {
			return nil, fmt.Errorf("the SDK has no filter %q", f.Op)
		}
		where = append(where, filter(f.Field, f.Value))
	}
	switch req.Op {
	case "put":
		return map[string]any{}, col.Put(req.Key, req.Document)
	case "get":
		var doc json.RawMessage
		found, err := col.Get(req.Key, &doc)
		return map[string]any{"found": found, "document": doc}, err
	case "delete":
		deleted, err := col.Delete(req.Key)
		return map[string]any{"deleted": deleted}, err
	case "query":
		page, err := col.Query(sdk.Query{Where: where, OrderBy: req.OrderBy, Desc: req.Desc, Limit: req.Limit, Cursor: req.Cursor})
		docs := []map[string]any{}
		for _, d := range page.Documents {
			docs = append(docs, map[string]any{"key": d.Key, "document": d.JSON})
		}
		return map[string]any{"documents": docs, "next": page.Next}, err
	case "count":
		n, err := col.Count(where...)
		return map[string]any{"count": n}, err
	}
	return nil, fmt.Errorf("the probe's storage route does not know %q", req.Op)
}

// value values req, positions of the kind kind of the plugin in dir: each unit of a lot is worth the lot's price plus
// 1 for each day since the lot opened. The first line of the file valuation-<kind> switches it: "cannot <symbol>
// <reason>" cannot value the positions of that symbol, for reason; "value <symbol> <amount>" values the positions of
// that symbol at amount on every date, whatever it is; "hang" answers only once the call has timed out;
// "fail <message>" fails; "storage <ops>" does the storage operations ops first, as the job verb storage does, gives
// their answers to record, and then values as without a file.
func value(c *sdk.Call, dir, kind string, req sdk.ValuationRequest, record func([]any)) (sdk.ValuationResult, error) {
	verb, rest := mode(dir, "valuation-"+kind)
	switch verb {
	case "hang":
		<-c.Done()
		return sdk.ValuationResult{}, c.Err()
	case "fail":
		return sdk.ValuationResult{}, errors.New(rest)
	case "storage":
		answers, err := storageOps(c, rest)
		if err != nil {
			return sdk.ValuationResult{}, err
		}
		record(answers)
		verb, rest = "", ""
	}
	cannot, why, _ := strings.Cut(rest, " ")
	out := req.NewResult()
	for i, p := range req.Positions {
		if verb == "cannot" && p.Symbol == cannot {
			out.CannotValue(i, why)
			continue
		}
		if verb == "value" && p.Symbol == cannot {
			v, err := decimal.NewFromString(why)
			if err != nil {
				return sdk.ValuationResult{}, err
			}
			for j := range req.Dates {
				out.Set(i, j, v)
			}
			continue
		}
		for j, date := range req.Dates {
			v := decimal.Zero
			day, _ := time.Parse(time.DateOnly, date)
			for _, l := range p.Lots {
				opened, _ := time.Parse(time.DateOnly, l.Opened)
				days := decimal.NewFromInt(int64(day.Sub(opened).Hours() / 24))
				v = v.Add(l.QuantityAt(date).Mul(l.Price.Add(days)))
			}
			out.Set(i, j, v)
		}
	}
	return out, nil
}

// job is a call of the job key of the plugin in dir, whose cursor counts the pieces done. It does what the first line of
// the file job-<key> says, read at each call: "done <summary>" (or no file) finishes; "continue <n>" continues until
// the n-th piece, then finishes; "crash <k>" continues until k pieces are done, then ends the process during the call;
// "notready <seconds> <reason>" waits that long; "error <message>" fails; "hang" never answers; "owner" finishes with
// the call's owner as the summary, "args" with the run's arguments; "enqueue <job> <args>" queues a run of the job with
// the JSON args, and finishes with the run's id and whether it is new; "converge <body>" converges the probe's own rows
// (see convergeJob); "call <op> <json body>" does the operation op the probe serves both as a route and to a job's call
// (see ledgerOps), as that route would with the body, and finishes with its answer as JSON, or fails with its error.
func job(c *sdk.Call, dir, key string, cursor, args json.RawMessage, ops map[string]func(*sdk.Call, json.RawMessage) (any, error)) (sdk.JobResult, error) {
	verb, rest := mode(dir, "job-"+key)
	var piece int
	json.Unmarshal(cursor, &piece) // 0 at first
	switch verb {
	case "", "done":
		return sdk.Done(rest), nil
	case "continue", "crash":
		n, _ := strconv.Atoi(rest)
		if verb == "crash" && piece >= n {
			os.Exit(3)
		}
		if verb == "continue" && piece+1 >= n {
			return sdk.Done(fmt.Sprintf("%d pieces", piece+1)), nil
		}
		return sdk.Continue(piece+1, 0), nil
	case "notready":
		seconds, reason, _ := strings.Cut(rest, " ")
		n, _ := strconv.Atoi(seconds)
		return sdk.NotReady(time.Now().Add(time.Duration(n)*time.Second), reason), nil
	case "error":
		return sdk.JobResult{}, errors.New(rest)
	case "hang":
		select {}
	case "owner":
		owner, err := c.Owner()
		return sdk.Done("owner " + owner), err
	case "args":
		return sdk.Done("args " + string(args)), nil
	case "enqueue":
		other, a, _ := strings.Cut(rest, " ")
		run, created, err := c.Jobs().Enqueue(other, json.RawMessage(a))
		return sdk.Done(fmt.Sprintf("%s %v", run, created)), err
	case "converge":
		return convergeJob(c, rest)
	case "call":
		name, body, _ := strings.Cut(rest, " ")
		op, ok := ops[name]
		if !ok {
			return sdk.JobResult{}, fmt.Errorf("the probe's job does not know %q", name)
		}
		answer, err := op(c, json.RawMessage(body))
		if err != nil {
			return sdk.JobResult{}, err
		}
		b, err := json.Marshal(answer)
		return sdk.Done(string(b)), err
	}
	return sdk.JobResult{}, fmt.Errorf("the probe's job does not know %q", verb)
}

// storageOps does each storage operation of the JSON list ops, each as the route storage's body, in turn, and returns
// their answers, the last of them {"error": message} when the SDK returned an error, which ends the list.
func storageOps(c *sdk.Call, ops string) ([]any, error) {
	var list []json.RawMessage
	if err := json.Unmarshal([]byte(ops), &list); err != nil {
		return nil, err
	}
	answers := []any{}
	for _, op := range list {
		out, err := storage(c, op)
		if err != nil {
			return append(answers, map[string]any{"error": err.Error()}), nil
		}
		answers = append(answers, out)
	}
	return answers, nil
}
