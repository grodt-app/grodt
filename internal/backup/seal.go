package backup

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"time"
	"uuid"

	"filippo.io/age"

	backupq "github.com/grodt-app/grodt/internal/backup/q"
	"github.com/grodt-app/grodt/internal/db"
)

// Encryption: with a passphrase set, a backup is sealed with age, the C2SP format, to an
// scrypt passphrase recipient at the library's default work factor, and named ….db.gz.age, so that `age -d` opens it
// without Grodt.

// SealedSuffix ends the name of a sealed backup.
const SealedSuffix = ".age"

// ErrWrongPassphrase is the answer for a sealed backup the passphrase does not open, or a file age cannot read.
var ErrWrongPassphrase = errors.New("wrong passphrase, or not a Grodt backup")

// GeneratePassphrase makes a passphrase of 10 words of the BIP39 English list joined by hyphens, as `age -p` makes one:
// about 110 bits.
func GeneratePassphrase() (string, error) {
	words := make([]string, 10)
	var b [2]byte
	for i := range words {
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		// 65536 is a multiple of 2048, so no word is more likely than another.
		words[i] = wordlist[binary.BigEndian.Uint16(b[:])%2048]
	}
	return strings.Join(words, "-"), nil
}

// ageHeader starts every age file.
var ageHeader = []byte("age-encryption.org/v1\n")

// IsSealed says whether the file r reads starts with age's header, without reading it.
func IsSealed(r *bufio.Reader) bool {
	b, _ := r.Peek(len(ageHeader))
	return bytes.Equal(b, ageHeader)
}

// seal returns a writer that seals what is written to it with passphrase and writes it to w; closing it writes the
// last chunk, and does not close w.
func seal(w io.Writer, passphrase string) (io.WriteCloser, error) {
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	return age.Encrypt(w, r)
}

// Unseal returns the backup a sealed file holds, read from r and opened with passphrase: ErrWrongPassphrase when it does
// not open it, or when r is no age file. Each chunk read is authenticated; a damaged one fails the read.
func Unseal(r io.Reader, passphrase string) (io.Reader, error) {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil { // an empty passphrase
		return nil, ErrWrongPassphrase
	}
	out, err := age.Decrypt(r, id)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	return out, nil
}

// Open opens the sealed backup f with stored, the passphrase stored in the database to be replaced, when there is one,
// and otherwise, or when stored does not open it, with the passphrase typed returns. It rewinds f before trying another
// passphrase, and returns ErrWrongPassphrase as it is.
func Open(f io.ReadSeeker, stored string, typed func() (string, error)) (r io.Reader, usedStored bool, err error) {
	if stored != "" {
		if r, err = Unseal(f, stored); err == nil {
			return r, true, nil
		} else if !errors.Is(err, ErrWrongPassphrase) {
			return nil, false, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, false, err
		}
	}
	passphrase, err := typed()
	if err != nil {
		return nil, false, err
	}
	r, err = Unseal(f, passphrase)
	return r, false, err
}

// LoadPassphrase reads the passphrase backups are sealed with, "" while none is set.
func LoadPassphrase(ctx context.Context, q Querier) (string, error) {
	passphrase, err := backupq.New().LoadPassphrase(ctx, q)
	if err != nil || passphrase == nil {
		return "", err
	}
	return *passphrase, nil
}

// PassphraseSet says whether backups are sealed.
func PassphraseSet(ctx context.Context, q Querier) (bool, error) {
	return backupq.New().PassphraseSet(ctx, q)
}

// SavePending stores id and the passphrase the server generated and answered once, until the user confirms that they
// saved it, replacing an older pending one.
func SavePending(ctx context.Context, q Querier, id uuid.UUID, passphrase string) error {
	return backupq.New().SavePending(ctx, q, backupq.SavePendingParams{PendingPassphrase: &passphrase, PendingID: &id})
}

// ConfirmPending makes the pending passphrase the one backups are sealed with, and clears it as pending; at is when it
// was confirmed. It says whether one was pending with id.
func ConfirmPending(ctx context.Context, q Querier, id uuid.UUID, at time.Time) (bool, error) {
	n, err := backupq.New().ConfirmPending(ctx, q, backupq.ConfirmPendingParams{
		ConfirmedAt: &db.Time{Time: at}, PendingID: &id})
	return n > 0, err
}

// LoadConfirmed reads the passphrase backups are sealed with, and when it was confirmed: "" and nil while none is set,
// and nil for one confirmed before Grodt recorded it.
func LoadConfirmed(ctx context.Context, q Querier) (passphrase string, confirmedAt *time.Time, err error) {
	row, err := backupq.New().LoadConfirmedPassphrase(ctx, q)
	if err != nil {
		return "", nil, err
	}
	if row.Passphrase != nil {
		passphrase = *row.Passphrase
	}
	if row.PassphraseConfirmedAt != nil {
		confirmedAt = &row.PassphraseConfirmedAt.Time
	}
	return passphrase, confirmedAt, nil
}

// RestoredUnencrypted says whether a restore brought back a backup with no passphrase, until one is confirmed.
func RestoredUnencrypted(ctx context.Context, q Querier) (bool, error) {
	return backupq.New().RestoredUnencrypted(ctx, q)
}
