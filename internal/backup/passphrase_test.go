package backup

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// wordPattern is every BIP39 English word: lower-case letters only.
var wordPattern = regexp.MustCompile(`^[a-z]+$`)

// GeneratePassphrase makes 10 words of the BIP39 English list, joined by hyphens; 20 of them are all different.
func TestAGeneratedPassphraseIsTenWordsOfTheList(t *testing.T) {
	if len(wordlist) != 2048 {
		t.Fatalf("the word list has %d words, want 2048", len(wordlist))
	}
	seen := make(map[string]bool, len(wordlist))
	for _, w := range wordlist {
		if !wordPattern.MatchString(w) {
			t.Errorf("the word list holds %q, want letters only", w)
		}
		if seen[w] {
			t.Errorf("the word list holds %q twice", w)
		}
		seen[w] = true
	}
	if wordlist[0] != "abandon" || wordlist[len(wordlist)-1] != "zoo" {
		t.Errorf("the word list starts with %q and ends with %q, want abandon and zoo", wordlist[0], wordlist[len(wordlist)-1])
	}

	generated := make(map[string]bool, 20)
	for range 20 {
		p, err := GeneratePassphrase()
		if err != nil {
			t.Fatal(err)
		}
		words := strings.Split(p, "-")
		if len(words) != 10 {
			t.Fatalf("a generated passphrase has %d words, want 10: %q", len(words), p)
		}
		for _, w := range words {
			if !seen[w] {
				t.Errorf("a generated passphrase holds %q, which is not in the word list", w)
			}
		}
		if generated[p] {
			t.Errorf("GeneratePassphrase made %q twice", p)
		}
		generated[p] = true
	}
}

// Confirming records when the passphrase was confirmed, and LoadConfirmed answers both it and that time.
func TestConfirmingRecordsWhenThePassphraseWasConfirmed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	id := uuid.NewV7()
	if err := SavePending(ctx, d, id, "ten words of the kit"); err != nil {
		t.Fatalf("saving the pending passphrase: %v", err)
	}
	at := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	if ok, err := ConfirmPending(ctx, d, id, at); err != nil || !ok {
		t.Fatalf("ConfirmPending = %v, %v; want the pending one confirmed", ok, err)
	}
	passphrase, confirmedAt, err := LoadConfirmed(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if want := "ten words of the kit"; passphrase != want {
		t.Errorf("LoadConfirmed's passphrase = %q, want %q", passphrase, want)
	}
	if confirmedAt == nil || !confirmedAt.Equal(at) {
		t.Errorf("LoadConfirmed's confirmedAt = %v, want %v", confirmedAt, at)
	}
}

// With no passphrase, LoadConfirmed answers "" and nil.
func TestLoadConfirmedWithNoPassphrase(t *testing.T) {
	t.Parallel()
	passphrase, confirmedAt, err := LoadConfirmed(context.Background(), dbtest.Seed(t))
	if err != nil {
		t.Fatal(err)
	}
	if passphrase != "" || confirmedAt != nil {
		t.Errorf("LoadConfirmed = %q, %v; want \"\" and nil", passphrase, confirmedAt)
	}
}
