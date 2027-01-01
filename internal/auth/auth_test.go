package auth

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCredentialErrors(t *testing.T) {
	for _, c := range []struct {
		username, password string
		want               []string // the fields with an error
	}{
		{"Adam", "eight ch", nil},
		{"a", strings.Repeat("x", 128), nil},
		{strings.Repeat("a", 32), "pässwörd", nil},
		{"a.b-c_D9", "12345678", nil},
		{"", "12345678", []string{"username"}},
		{strings.Repeat("a", 33), "12345678", []string{"username"}},
		{"ad am", "12345678", []string{"username"}},
		{"ádám", "12345678", []string{"username"}},
		{"adam@home", "12345678", []string{"username"}},
		{"adam\n", "12345678", []string{"username"}},
		{"adam", "1234567", []string{"password"}},
		{"adam", "pässwö", []string{"password"}}, // 6 characters in 8 bytes
		{"adam", strings.Repeat("x", 129), []string{"password"}},
		{"", "", []string{"password", "username"}},
	} {
		if got := slices.Sorted(maps.Keys(CredentialErrors(c.username, c.password))); !slices.Equal(got, c.want) {
			t.Errorf("CredentialErrors(%q, %q) has errors for %v, want %v", c.username, c.password, got, c.want)
		}
	}
}

func TestASessionEnds30DaysAfterItsLastUse(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		lastUsed       time.Duration // before now
		expired, touch bool
	}{
		{0, false, false},
		{59 * time.Minute, false, false},
		{time.Hour, false, true},
		{29 * 24 * time.Hour, false, true},
		{30*24*time.Hour - time.Second, false, true},
		{30 * 24 * time.Hour, true, true},
		{400 * 24 * time.Hour, true, true},
	} {
		if expired, touch := SessionAge(now.Add(-c.lastUsed), now); expired != c.expired || touch != c.touch {
			t.Errorf("last used %v ago: expired %v, touch %v; want %v, %v", c.lastUsed, expired, touch, c.expired, c.touch)
		}
	}
}

func TestAPasswordHashKeepsItsOwnParameters(t *testing.T) {
	hash, err := HashPassword("password-for-tests")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "scrypt$65536$8$1$") {
		t.Errorf("hash %q does not start with its parameters", hash)
	}
	// A hash made with cheaper parameters, as an older version might have: "password-for-tests" with N=16, r=1,
	// p=1 and the salt "salt-for-tests".
	old := "scrypt$16$1$1$c2FsdC1mb3ItdGVzdHM$sI06EPvJZsJyr3jmdlbTuwHI4NDLraDr5+9PRFUQ5GQ"
	for _, c := range []struct {
		hash, password string
		want           bool
	}{
		{hash, "password-for-tests", true},
		{hash, "Password-for-tests", false},
		{old, "password-for-tests", true},
		{old, "password-for-test", false},
	} {
		if ok, err := PasswordMatches(c.hash, c.password); err != nil || ok != c.want {
			t.Errorf("PasswordMatches(%.20s…, %q) = %v, %v; want %v", c.hash, c.password, ok, err, c.want)
		}
	}
	if _, err := PasswordMatches("plain", "plain"); err == nil {
		t.Error("PasswordMatches accepted a hash that is not scrypt")
	}
}

func TestASetupCodeMayBeTypedInLowerCaseAndWithoutDashes(t *testing.T) {
	want := SetupCodeHash("ABCD-EFGH-JKMN")
	for _, typed := range []string{"abcd-efgh-jkmn", "ABCDEFGHJKMN", " abcd efgh jkmn "} {
		if string(SetupCodeHash(typed)) != string(want) {
			t.Errorf("%q does not match ABCD-EFGH-JKMN", typed)
		}
	}
}
