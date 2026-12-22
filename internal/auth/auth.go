// Package auth keeps the tracker's optional password.
//
// By default there is none: whoever can reach the server can use it. The
// investor may set one in Settings, change it, or remove it again. What is
// kept is not the password but a key derived from it (PBKDF2, with a salt
// of its own), in a small file beside the record that only the server's
// user can read.
//
// A Keeper answers three questions for the server: is a password required,
// is this the password, and is this session token good. The token is
// derived from the key, not stored, so a restart signs nobody out and a
// change of password signs everybody out.
//
// A password can instead be fixed by whoever starts the server (the
// HHF_PASSWORD variable, a password file, the Android app). A fixed
// password cannot be changed or removed through the Keeper.
package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// MinLength is the shortest password Set accepts.
const MinLength = 8

// DefaultCost is the number of PBKDF2 rounds a new key is derived with.
const DefaultCost = 600_000

// maxCost bounds what a file may ask for, so a damaged or planted file
// cannot make every sign-in take minutes.
const maxCost = 10_000_000

var (
	// ErrFixed is returned by Set and Clear when the password was fixed by
	// the server's configuration.
	ErrFixed = errors.New("the password is set by the server's configuration and cannot be changed here")
	// ErrTooShort is returned by Set for a password under MinLength.
	ErrTooShort = fmt.Errorf("a password needs at least %d characters", MinLength)
)

// tokenLabel is what a key signs to make a session token.
const tokenLabel = "hhf-session-v1"

// FixedToken is the session token for a fixed password. It depends on the
// password alone, so a client that chose the password (the Android app)
// can work the token out for itself.
func FixedToken(password string) string {
	return sign([]byte(password))
}

func sign(key []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(tokenLabel))
	return hex.EncodeToString(mac.Sum(nil))
}

// file is what is kept on disk.
type file struct {
	Version int    `json:"version"`
	Cost    int    `json:"cost"`
	Salt    string `json:"salt"`
	Key     string `json:"key"`
}

// Keeper holds the password in force, if any. It is safe for concurrent
// use. The zero value is not usable: make one with Open or Fixed.
type Keeper struct {
	mu    sync.RWMutex
	path  string // empty for a fixed password
	fixed string // the fixed password, if any
	cost  int    // rounds for the next Set
	made  int    // rounds the key in force was derived with
	salt  []byte
	key   []byte // nil when no password is set
	token string // "" when no password is set
}

// Fixed returns a Keeper for a password chosen by whoever starts the
// server. An empty password means none is required; either way Set and
// Clear return ErrFixed.
func Fixed(password string) *Keeper {
	k := &Keeper{fixed: password}
	if password != "" {
		k.token = FixedToken(password)
	}
	return k
}

// Open returns a Keeper whose password is kept in the file at path. A file
// that does not exist means no password is set; one that cannot be read or
// understood is an error, because carrying on without a password the
// investor set would be the wrong way to fail.
func Open(path string) (*Keeper, error) {
	if path == "" {
		return nil, errors.New("auth: no path for the password file")
	}
	k := &Keeper{path: path, cost: DefaultCost}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the password file: %w", err)
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("the password file %s cannot be read (%v); delete it to remove the password", path, err)
	}
	salt, err1 := hex.DecodeString(f.Salt)
	key, err2 := hex.DecodeString(f.Key)
	if f.Version != 1 || err1 != nil || err2 != nil || len(salt) < 8 || len(key) != sha256.Size || f.Cost < 1 || f.Cost > maxCost {
		return nil, fmt.Errorf("the password file %s is not one this program wrote; delete it to remove the password", path)
	}
	k.made, k.salt, k.key, k.token = f.Cost, salt, key, sign(key)
	return k, nil
}

// SetCost changes the number of rounds the next Set derives its key with.
// It exists for tests, which have no use for a slow key; a key already on
// file keeps the cost it was made with.
func (k *Keeper) SetCost(rounds int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if rounds > 0 {
		k.cost = rounds
	}
}

// Managed reports whether the password can be set and removed here, as
// opposed to fixed by the server's configuration.
func (k *Keeper) Managed() bool { return k.path != "" }

// Required reports whether a password is in force.
func (k *Keeper) Required() bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.token != ""
}

// Valid reports whether token is the session token for the password in
// force. With no password in force every token is valid, the empty one
// included.
func (k *Keeper) Valid(token string) bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.token == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(k.token)) == 1
}

// Login checks a password and, if it is the one in force, returns the
// session token for it. With no password in force it returns "", true.
func (k *Keeper) Login(password string) (token string, ok bool) {
	k.mu.RLock()
	want, fixed, salt, key, cost := k.token, k.fixed, k.salt, k.key, k.made
	k.mu.RUnlock()
	if want == "" {
		return "", true
	}
	var got string
	if fixed != "" {
		got = FixedToken(password)
	} else {
		derived, err := derive(password, salt, cost, len(key))
		if err != nil {
			return "", false
		}
		got = sign(derived)
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return "", false
	}
	return want, true
}

func derive(password string, salt []byte, cost, size int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, cost, size)
}

// Set puts a password in force, replacing any other, and returns its
// session token. Tokens for the previous password stop being valid. The
// file is written before the change takes effect, so a failure to write
// leaves things as they were.
func (k *Keeper) Set(password string) (token string, err error) {
	if !k.Managed() {
		return "", ErrFixed
	}
	if len([]rune(password)) < MinLength {
		return "", ErrTooShort
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := derive(password, salt, k.cost, sha256.Size)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(file{Version: 1, Cost: k.cost, Salt: hex.EncodeToString(salt), Key: hex.EncodeToString(key)})
	if err != nil {
		return "", err
	}
	if err := writeFile(k.path, append(b, '\n')); err != nil {
		return "", fmt.Errorf("saving the password: %w", err)
	}
	k.made, k.salt, k.key, k.token = k.cost, salt, key, sign(key)
	return k.token, nil
}

// Clear removes the password, so none is required. Clearing when none is
// set is not an error.
func (k *Keeper) Clear() error {
	if !k.Managed() {
		return ErrFixed
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := os.Remove(k.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing the password: %w", err)
	}
	k.made, k.salt, k.key, k.token = 0, nil, nil, ""
	return nil
}

// writeFile replaces path with b by rename, readable by its owner alone.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
