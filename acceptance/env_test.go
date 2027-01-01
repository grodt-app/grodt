package acceptance

import (
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

// testEnv records the variables setEnv sets, by the name of the test that set them.
var testEnv = struct {
	sync.Mutex
	byTest map[string]map[string]string
}{byTest: map[string]map[string]string{}}

// setEnv sets key to value for the grodt processes the test and its subtests start. Unlike testing's Setenv it doesn't
// touch the process environment, so tests may run in parallel.
func setEnv(t testing.TB, key, value string) {
	t.Helper()
	name := t.Name()
	testEnv.Lock()
	defer testEnv.Unlock()
	vars, ok := testEnv.byTest[name]
	if !ok {
		vars = map[string]string{}
		testEnv.byTest[name] = vars
		t.Cleanup(func() {
			testEnv.Lock()
			defer testEnv.Unlock()
			delete(testEnv.byTest, name)
		})
	}
	vars[key] = value
}

// envSetter is the setEnv a shared apitest helper uses, for the servers the acceptance tests start.
func envSetter(t testing.TB) func(key, value string) {
	return func(key, value string) { setEnv(t, key, value) }
}

// envFor returns the variables t's processes get, as key=value pairs sorted by key: those the tests it is within set,
// each overriding the one before it, and then those t set itself.
func envFor(t testing.TB) []string {
	testEnv.Lock()
	vars := map[string]string{}
	for _, name := range envNames(t.Name()) {
		for k, v := range testEnv.byTest[name] {
			vars[k] = v
		}
	}
	testEnv.Unlock()
	pairs := make([]string, 0, len(vars))
	for k, v := range vars {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	return pairs
}

// envNames returns name and the names it is within, outermost first: TestA, TestA/b and TestA/b/c for TestA/b/c.
func envNames(name string) []string {
	names := []string{name}
	for {
		i := strings.LastIndex(name, "/")
		if i < 0 {
			break
		}
		name = name[:i]
		names = append(names, name)
	}
	slices.Reverse(names)
	return names
}

// getEnv returns the value envFor(t) would give key, or os.Getenv(key) when no test level set it.
func getEnv(t testing.TB, key string) string {
	t.Helper()
	for _, pair := range envFor(t) {
		if k, v, _ := strings.Cut(pair, "="); k == key {
			return v
		}
	}
	return os.Getenv(key)
}
