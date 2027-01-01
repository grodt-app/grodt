package auth_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestUpdateMeChangesOnlyTheFieldsSent starts every row from a fresh database with Adam as CreateUser makes him: no
// currency, no time zone and the default locale, so that no row depends on what an earlier one wrote.
func TestUpdateMeChangesOnlyTheFieldsSent(t *testing.T) {
	t.Parallel()
	for _, step := range []struct {
		name string
		in   api.MeUpdate
		want api.Me
	}{
		{"nothing sent", api.MeUpdate{}, api.Me{Username: "Adam", Locale: "en-GB"}},
		{"the home currency", api.MeUpdate{HomeCurrency: new("HUF")},
			api.Me{Username: "Adam", HomeCurrency: new("HUF"), Locale: "en-GB"}},
		{"the time zone", api.MeUpdate{TimeZone: new("Europe/Budapest")},
			api.Me{Username: "Adam", TimeZone: new("Europe/Budapest"), Locale: "en-GB"}},
		{"the locale", api.MeUpdate{Locale: new("hu-HU")},
			api.Me{Username: "Adam", Locale: "hu-HU"}},
		{"the username", api.MeUpdate{Username: new("adam.b")},
			api.Me{Username: "adam.b", Locale: "en-GB"}},
		{"all four", api.MeUpdate{Username: new("adam.b"), HomeCurrency: new("EUR"), TimeZone: new("America/Argentina/Buenos_Aires"), Locale: new("en-US")},
			api.Me{Username: "adam.b", HomeCurrency: new("EUR"), TimeZone: new("America/Argentina/Buenos_Aires"), Locale: "en-US"}},
	} {
		t.Run(step.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d := dbtest.Open(t)
			adam := mustUser(t, d, "Adam")
			got, err := auth.UpdateMe(ctx, d, adam.ID, step.in.Username, step.in.HomeCurrency, step.in.TimeZone, step.in.Locale)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, step.want) {
				t.Errorf("UpdateMe(%+v) = %+v, want %+v", step.in, got, step.want)
			}
			user, _, err := auth.UserByUsername(ctx, d, got.Username)
			if err != nil {
				t.Fatal(err)
			}
			if read := (api.Me{Username: user.Username, HomeCurrency: user.HomeCurrency, TimeZone: user.TimeZone, Locale: user.Locale}); !reflect.DeepEqual(read, step.want) {
				t.Errorf("the user read back after UpdateMe(%+v) = %+v, want %+v", step.in, read, step.want)
			}
		})
	}
}

func TestAUsernameIsUniqueWithoutRegardToCapitals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Open(t)
	adam := mustUser(t, d, "Adam")
	mustUser(t, d, "Eve")

	for _, name := range []string{"Eve", "eve", "EVE"} {
		if _, err := auth.UpdateMe(ctx, d, adam.ID, &name, nil, nil, nil); !db.IsUniqueViolation(err) {
			t.Errorf("renaming Adam to %q = %v, want a unique violation", name, err)
		}
	}
}

func TestChangePasswordEndsTheOtherSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Open(t)
	adam := mustUser(t, d, "Adam")
	now := time.Now()
	var tokens []string
	for range 3 {
		token, err := auth.StartSession(ctx, d, adam.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
	}

	const newPassword = "new-password-for-tests"
	if err := auth.ChangePassword(ctx, d, auth.NewHasher(auth.MaxHashes), adam.ID, testPassword, newPassword,
		auth.TokenHash(tokens[0])); err != nil {
		t.Fatal(err)
	}

	// The session that changed the password goes on.
	if _, _, err := auth.Session(ctx, d, tokens[0], now); err != nil {
		t.Errorf("the session that changed the password = %v, want it to remain", err)
	}
	// The user's other sessions are gone.
	for _, token := range tokens[1:] {
		if _, _, err := auth.Session(ctx, d, token, now); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("the session %q = %v, want ErrNoSession", token, err)
		}
	}
	// The new password matches, and the old one does not.
	if _, ok, err := auth.CheckPassword(ctx, d, auth.NewHasher(auth.MaxHashes), "Adam", newPassword); err != nil || !ok {
		t.Errorf("CheckPassword(Adam, the new password) = %v, %v; want true", ok, err)
	}
	if _, ok, err := auth.CheckPassword(ctx, d, auth.NewHasher(auth.MaxHashes), "Adam", testPassword); err != nil || ok {
		t.Errorf("CheckPassword(Adam, the old password) = %v, %v; want false", ok, err)
	}
}

// A change that breaks a rule writes nothing and ends no session: the current password must match, and the new one must
// pass PasswordValid.
func TestChangePasswordWritesNothingWhenItRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                 string
		current, new         string
		wantCurrent, wantNew bool
	}{
		{"the wrong current password", "not-the-password", "new-password-for-tests", true, false},
		{"a new password that is too short", testPassword, "short", false, true},
		{"both wrong", "not-the-password", "short", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d := dbtest.Open(t)
			adam := mustUser(t, d, "Adam")
			now := time.Now()
			var tokens []string
			for range 2 {
				token, err := auth.StartSession(ctx, d, adam.ID, now)
				if err != nil {
					t.Fatal(err)
				}
				tokens = append(tokens, token)
			}
			before, err := auth.PasswordHash(ctx, d, adam.ID)
			if err != nil {
				t.Fatal(err)
			}

			err = auth.ChangePassword(ctx, d, auth.NewHasher(auth.MaxHashes), adam.ID, c.current, c.new,
				auth.TokenHash(tokens[0]))
			var refused *auth.PasswordInvalid
			if !errors.As(err, &refused) {
				t.Fatalf("ChangePassword = %v, want a *PasswordInvalid", err)
			}
			if refused.CurrentPassword != c.wantCurrent || refused.NewPassword != c.wantNew {
				t.Errorf("ChangePassword refused current %v, new %v; want current %v, new %v",
					refused.CurrentPassword, refused.NewPassword, c.wantCurrent, c.wantNew)
			}
			if after, err := auth.PasswordHash(ctx, d, adam.ID); err != nil || after != before {
				t.Errorf("the password hash after the refusal = %q, %v; want it unchanged", after, err)
			}
			for _, token := range tokens {
				if _, _, err := auth.Session(ctx, d, token, now); err != nil {
					t.Errorf("the session %q after the refusal = %v, want it to remain", token, err)
				}
			}
		})
	}
}

// The write refuses an empty hash, so that no password is ever set to none.
