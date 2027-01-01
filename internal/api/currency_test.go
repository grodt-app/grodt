package api

import (
	"regexp"
	"testing"
)

func TestTheCurrencyTable(t *testing.T) {
	// The 29 ECB reference currencies and EUR; a change to the ECB's list should be a deliberate edit of this number.
	if len(Currencies) != 30 {
		t.Errorf("%d currencies, want 30", len(Currencies))
	}
	code := regexp.MustCompile(`^[A-Z]{3}$`)
	for c, minor := range Currencies {
		if !code.MatchString(c) || minor < 0 || minor > 3 {
			t.Errorf("currency %q with minor unit %d: want three capital letters and 0 to 3 decimals", c, minor)
		}
	}
	for c, want := range map[string]int{"EUR": 2, "USD": 2, "HUF": 0, "JPY": 0, "ISK": 0, "KRW": 0} {
		if got, ok := Currencies[c]; !ok || got != want {
			t.Errorf("Currencies[%q] = %d, %v; want %d", c, got, ok, want)
		}
	}
}
