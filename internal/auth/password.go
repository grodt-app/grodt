package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// The scrypt cost of a new hash: about 240 ms and 64 MiB on a Raspberry Pi 5 (measured 2026-11-19). Each hash
// stores its own parameters, so raising these leaves older hashes valid.
const (
	scryptN      = 1 << 16
	scryptR      = 8
	scryptP      = 1
	scryptKeyLen = 32
)

// At most this many hashes run at once in one server: 128 MiB of memory at most, and a Raspberry Pi keeps two of its
// four cores for everything else. Two hashes a quarter second each still allow eight logins a second.
const MaxHashes = 2

// HashPassword returns "scrypt$N$r$p$salt$key", with salt and key in unpadded base64.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, scryptKeyLen)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("scrypt$%d$%d$%d$%s$%s", scryptN, scryptR, scryptP, b64(salt), b64(key)), nil
}

// PasswordMatches says whether password matches hash, a result of HashPassword with any parameters.
func PasswordMatches(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "scrypt" {
		return false, fmt.Errorf("a password hash is not in the form scrypt$N$r$p$salt$key")
	}
	var n, r, p int
	if _, err := fmt.Sscanf(parts[1]+" "+parts[2]+" "+parts[3], "%d %d %d", &n, &r, &p); err != nil {
		return false, fmt.Errorf("a password hash has unreadable parameters: %w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	got, err := scrypt.Key([]byte(password), salt, n, r, p, len(want))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
