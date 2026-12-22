package auth

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func open(t *testing.T, path string) *Keeper {
	t.Helper()
	k, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	k.SetCost(10)
	return k
}

func TestNoPasswordByDefault(t *testing.T) {
	k := open(t, filepath.Join(t.TempDir(), "hhf.auth.json"))
	if k.Required() || !k.Managed() {
		t.Fatalf("required %v, managed %v", k.Required(), k.Managed())
	}
	if !k.Valid("") || !k.Valid("anything") {
		t.Error("with no password every token should be valid")
	}
	if tok, ok := k.Login("whatever"); !ok || tok != "" {
		t.Errorf("login with no password = %q, %v", tok, ok)
	}
	if err := k.Clear(); err != nil {
		t.Errorf("clearing nothing: %v", err)
	}
}

func TestSetLoginChangeClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "hhf.auth.json")
	k := open(t, path)

	tok, err := k.Set("correct horse")
	if err != nil || tok == "" {
		t.Fatalf("set: %q, %v", tok, err)
	}
	if !k.Required() || !k.Valid(tok) || k.Valid("") || k.Valid(tok+"0") {
		t.Fatal("the new password is not in force")
	}
	if got, ok := k.Login("correct horse"); !ok || got != tok {
		t.Errorf("login = %q, %v", got, ok)
	}
	if _, ok := k.Login("Correct horse"); ok {
		t.Error("a wrong password signed in")
	}

	// The file is private and holds neither the password nor the token.
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v, err %v", info.Mode(), err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "correct horse") || strings.Contains(string(b), tok) {
		t.Errorf("the file gives the password or the token away: %s", b)
	}

	// A restart keeps the password and the sessions.
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Required() || !again.Valid(tok) {
		t.Fatal("reopening lost the password")
	}
	if got, ok := again.Login("correct horse"); !ok || got != tok {
		t.Errorf("login after reopening = %q, %v", got, ok)
	}

	// Changing it signs the old sessions out, even to the same password.
	tok2, err := k.Set("correct horse")
	if err != nil || tok2 == tok || k.Valid(tok) || !k.Valid(tok2) {
		t.Fatalf("change: %q vs %q, err %v", tok2, tok, err)
	}

	if err := k.Clear(); err != nil {
		t.Fatal(err)
	}
	if k.Required() || !k.Valid("") {
		t.Error("clear left a password in force")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("clear left the file: %v", err)
	}
}

func TestSetRefusesAShortPassword(t *testing.T) {
	k := open(t, filepath.Join(t.TempDir(), "a.json"))
	if _, err := k.Set("seven77"); !errors.Is(err, ErrTooShort) {
		t.Errorf("err = %v", err)
	}
	if k.Required() {
		t.Error("a refused password took effect")
	}
	// Characters are counted, not bytes.
	if _, err := k.Set("pässwörd"); err != nil {
		t.Errorf("eight characters refused: %v", err)
	}
}

func TestSetFailsClosedWhenTheFileCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-directory")
	k := open(t, filepath.Join(blocker, "a.json"))
	// A file now stands where the password file's directory would go.
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Set("long enough"); err == nil {
		t.Fatal("set succeeded with nowhere to save")
	}
	if k.Required() {
		t.Error("an unsaved password took effect")
	}
}

func TestFixed(t *testing.T) {
	k := Fixed("s3cret")
	if !k.Required() || k.Managed() {
		t.Fatalf("required %v, managed %v", k.Required(), k.Managed())
	}
	tok, ok := k.Login("s3cret")
	if !ok || tok != FixedToken("s3cret") || !k.Valid(tok) {
		t.Errorf("login = %q, %v", tok, ok)
	}
	if _, ok := k.Login("s3cret "); ok {
		t.Error("a wrong password signed in")
	}
	if _, err := k.Set("another one"); !errors.Is(err, ErrFixed) {
		t.Errorf("set: %v", err)
	}
	if err := k.Clear(); !errors.Is(err, ErrFixed) {
		t.Errorf("clear: %v", err)
	}

	none := Fixed("")
	if none.Required() || none.Managed() || !none.Valid("") {
		t.Error("an empty fixed password should require nothing")
	}
	if _, err := none.Set("another one"); !errors.Is(err, ErrFixed) {
		t.Errorf("set: %v", err)
	}
}

func TestOpenRefusesAFileItDidNotWrite(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"not json":     "hunter2\n",
		"wrong fields": `{"version":1,"cost":10,"salt":"zz","key":"00"}`,
		"newer":        `{"version":2,"cost":10,"salt":"00112233445566778899aabbccddeeff","key":"` + strings.Repeat("ab", 32) + `"}`,
		"absurd cost":  `{"version":1,"cost":2000000000,"salt":"00112233445566778899aabbccddeeff","key":"` + strings.Repeat("ab", 32) + `"}`,
		"empty":        "",
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if k, err := Open(path); err == nil {
			t.Errorf("%s: opened, required=%v", name, k.Required())
		}
	}
	if _, err := Open(""); err == nil {
		t.Error("an empty path opened")
	}
}

func TestConcurrentUse(t *testing.T) {
	k := open(t, filepath.Join(t.TempDir(), "a.json"))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				switch (i + j) % 4 {
				case 0:
					_, _ = k.Set("long enough")
				case 1:
					_ = k.Clear()
				case 2:
					k.Login("long enough")
				default:
					k.Valid("x")
					k.Required()
				}
			}
		}(i)
	}
	wg.Wait()
}
