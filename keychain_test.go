package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gotd/td/session"
)

const secret = `{"Version":1,"Data":{"AuthKey":"rất bí mật"}}`

// fakeKeychain answers like the macOS Keychain, without one.
type fakeKeychain struct {
	key   []byte
	err   error // the Keychain is locked, or says no
	asked int
}

func (f *fakeKeychain) ask(_ context.Context, create bool) ([]byte, error) {
	f.asked++
	if f.err != nil {
		return nil, f.err
	}
	if f.key == nil {
		if !create {
			return nil, errNoKey
		}
		f.key = bytes.Repeat([]byte{7}, keySize)
	}
	return f.key, nil
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func content(dir, name string) string { return readLog(filepath.Join(dir, name)) }

// load starts the app anew: a new storage over the same folder and Keychain.
func load(t *testing.T, dir string, k *fakeKeychain) string {
	t.Helper()
	b, err := (&sealedSession{dir: dir, ask: k.ask}).LoadSession(context.Background())
	if err != nil {
		t.Fatalf("the session must load: %v", err)
	}
	return string(b)
}

func TestSessionFileIsSealed(t *testing.T) {
	dir, k := t.TempDir(), &fakeKeychain{}
	put(t, dir, plainFile, secret)
	if got := load(t, dir, k); got != secret {
		t.Fatalf("the first start still has the session: %q", got)
	}
	if !fileMissing(filepath.Join(dir, plainFile)) {
		t.Fatal("the open file is gone once the sealed one is in place")
	}
	if b := content(dir, sealedFile); b == "" || bytes.Contains([]byte(b), []byte("AuthKey")) {
		t.Fatalf("the sealed file gives nothing away: %q", b)
	}
	if st, err := os.Stat(filepath.Join(dir, sealedFile)); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("only the user can read it: %v %v", st, err)
	}
	if got := load(t, dir, k); got != secret {
		t.Fatalf("the next start reads the sealed file: %q", got)
	}
	s := &sealedSession{dir: dir, ask: k.ask}
	if err := s.StoreSession(context.Background(), []byte("mới")); err != nil {
		t.Fatal(err)
	}
	if got := load(t, dir, k); got != "mới" || !fileMissing(filepath.Join(dir, plainFile)) {
		t.Fatalf("a change is stored sealed: %q", got)
	}
	k.asked = 0
	for range 3 { // every reconnect loads and stores
		_, _ = s.LoadSession(context.Background())
		_ = s.StoreSession(context.Background(), []byte("mới"))
	}
	if k.asked != 0 {
		t.Fatalf("the Keychain is asked once per run, not %d times more", k.asked)
	}
}

func TestNoSessionYet(t *testing.T) {
	k := &fakeKeychain{}
	put(t, t.TempDir(), "x", "")
	dir := t.TempDir()
	for _, prepare := range []func(){func() {}, func() { put(t, dir, plainFile, "") }} {
		prepare()
		if _, err := (&sealedSession{dir: dir, ask: k.ask}).LoadSession(context.Background()); !errors.Is(err, session.ErrNotFound) {
			t.Fatalf("no session means signing in: %v", err)
		}
	}
	if k.asked != 0 {
		t.Fatal("nothing to open: the Keychain is left alone")
	}
}

func TestSessionStaysWhenTheKeychainSaysNo(t *testing.T) {
	dir, k := t.TempDir(), &fakeKeychain{err: errors.New("locked")}
	put(t, dir, plainFile, secret)
	s := &sealedSession{dir: dir, ask: k.ask}
	b, err := s.LoadSession(context.Background())
	if err != nil || string(b) != secret || content(dir, plainFile) != secret {
		t.Fatalf("without a Keychain everything goes on as before: %q %v", b, err)
	}
	if s.unsealed() == nil {
		t.Fatal("the user is told that the file is still open")
	}
	if err := s.StoreSession(context.Background(), []byte("mới")); err != nil || content(dir, plainFile) != "mới" {
		t.Fatalf("changes are kept in the open file: %q %v", content(dir, plainFile), err)
	}
	if k.asked != 1 {
		t.Fatalf("a Keychain that said no is not asked again in this run (a password window each time): %d", k.asked)
	}
	k.err = nil
	if got := load(t, dir, k); got != "mới" || !fileMissing(filepath.Join(dir, plainFile)) {
		t.Fatalf("the next start seals it: %q", got)
	}
}

func TestSessionStaysWhenTheSealedFileCannotBeWritten(t *testing.T) {
	dir, k := t.TempDir(), &fakeKeychain{}
	put(t, dir, plainFile, secret)
	if err := os.Mkdir(filepath.Join(dir, sealedFile+".tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := load(t, dir, k); got != secret || content(dir, plainFile) != secret {
		t.Fatalf("the open file goes only after the sealed one is there: %q", got)
	}
}

func TestSealedSessionThatCannotBeOpened(t *testing.T) {
	good := &fakeKeychain{}
	for name, k := range map[string]*fakeKeychain{
		"locked":    {err: errors.New("locked")},
		"no key":    {},
		"other key": {key: bytes.Repeat([]byte{8}, keySize)},
	} {
		dir := t.TempDir()
		put(t, dir, plainFile, secret)
		load(t, dir, good)
		before := content(dir, sealedFile)
		_, err := (&sealedSession{dir: dir, ask: k.ask}).LoadSession(context.Background())
		if err == nil || errors.Is(err, session.ErrNotFound) { // not found would sign in again and overwrite it
			t.Fatalf("%s: the app stops and says why: %v", name, err)
		}
		if content(dir, sealedFile) != before || name == "no key" && k.key != nil {
			t.Fatalf("%s: nothing is replaced", name)
		}
	}
	dir := t.TempDir()
	put(t, dir, sealedFile, "x")
	if _, err := (&sealedSession{dir: dir, ask: good.ask}).LoadSession(context.Background()); err == nil || errors.Is(err, session.ErrNotFound) {
		t.Fatalf("a damaged file is an error too: %v", err)
	}
}

func TestOpenSessionFileWins(t *testing.T) { // an older version signed in after the file was sealed
	dir, k := t.TempDir(), &fakeKeychain{}
	put(t, dir, plainFile, "cũ")
	load(t, dir, k)
	put(t, dir, plainFile, secret)
	if got := load(t, dir, k); got != secret {
		t.Fatalf("the newer sign-in counts: %q", got)
	}
	if got := load(t, dir, k); got != secret || !fileMissing(filepath.Join(dir, plainFile)) {
		t.Fatalf("and is sealed in turn: %q", got)
	}
}

func TestMacKeychain(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	// A throwaway Keychain. It must exist: given a path that does not, the tool uses the user's own without a word.
	chain := filepath.Join(t.TempDir(), "test.keychain-db")
	if out, err := exec.Command(securityTool, "create-keychain", "-p", "x", chain).CombinedOutput(); err != nil {
		t.Skipf("no test keychain here: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command(securityTool, "delete-keychain", chain).Run() })
	if fileMissing(chain) {
		t.Skip("the test keychain is not where it was asked for")
	}
	ctx := context.Background()
	if _, err := keyFrom(ctx, chain, false); !errors.Is(err, errNoKey) {
		t.Fatalf("no key yet: %v", err)
	}
	k1, err := keyFrom(ctx, chain, true)
	if err != nil || len(k1) != keySize || bytes.Equal(k1, make([]byte, keySize)) {
		t.Fatalf("a new random key: %d bytes %v", len(k1), err)
	}
	for _, create := range []bool{false, true} {
		if k2, err := keyFrom(ctx, chain, create); err != nil || !bytes.Equal(k1, k2) {
			t.Fatalf("the same key from then on: %v", err)
		}
	}
}
