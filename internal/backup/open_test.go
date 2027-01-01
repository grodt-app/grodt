package backup

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// sealedForTest returns content sealed with passphrase, as a backup is.
func sealedForTest(t *testing.T, passphrase, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := seal(&buf, passphrase)
	if err != nil {
		t.Fatalf("sealing with %q: %v", passphrase, err)
	}
	if _, err := io.WriteString(w, content); err != nil {
		t.Fatalf("writing the content: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("closing the sealed file: %v", err)
	}
	return buf.Bytes()
}

func TestOpen(t *testing.T) {
	const content = "a backup's bytes"
	typed := func(passphrase string) func() (string, error) {
		return func() (string, error) { return passphrase, nil }
	}
	for _, c := range []struct {
		name    string
		file    []byte
		stored  string
		typed   func() (string, error)
		used    bool
		wantErr error
	}{
		{"the stored passphrase opens it", sealedForTest(t, "stored-passphrase", content),
			"stored-passphrase", typed("wrong-passphrase"), true, nil},
		{"a wrong stored passphrase, then the typed one opens it", sealedForTest(t, "typed-passphrase", content),
			"wrong-passphrase", typed("typed-passphrase"), false, nil},
		{"no stored passphrase, and the typed one opens it", sealedForTest(t, "typed-passphrase", content),
			"", typed("typed-passphrase"), false, nil},
		{"both passphrases are wrong", sealedForTest(t, "other-passphrase", content),
			"wrong-passphrase", typed("also-wrong"), false, ErrWrongPassphrase},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, used, err := Open(bytes.NewReader(c.file), c.stored, c.typed)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("Open = %v, want %v", err, c.wantErr)
			}
			if used != c.used {
				t.Errorf("Open says it used the stored passphrase = %v, want %v", used, c.used)
			}
			if err != nil {
				return
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("reading what Open returned: %v", err)
			}
			if string(got) != content {
				t.Errorf("Open returned %q, want %q", got, content)
			}
		})
	}
}
