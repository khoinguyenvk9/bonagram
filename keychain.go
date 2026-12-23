package main

// The session is full access to the account, so on macOS its file is encrypted with a random key that lives in
// the Keychain: a copy of the config folder or a backup of it opens nothing. The Keychain holds the key and not
// the session itself, because its command line tool cuts what it reads at 4096 bytes and a session is longer.

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
)

const (
	plainFile    = "session.json" // the session as gotd writes it
	sealedFile   = "session.enc"  // the same, encrypted
	sealMark     = "bonagram session 1"
	keySize      = 32 // AES-256
	securityTool = "/usr/bin/security"
	keyService   = "bonagram"
	keyAccount   = "session-key"
	keyNotFound  = 44          // the exit code of the tool when there is no such item
	keyWait      = time.Minute // macOS may be asking the user for the Keychain password
)

var errNoKey = errors.New("không có khoá \"" + keyService + "\" trong Keychain")

// sealedSession is gotd's session storage over the encrypted file. An open file that is still there counts and is
// sealed when read: it is from before, or an older version signed in later.
type sealedSession struct {
	dir string
	ask func(ctx context.Context, create bool) ([]byte, error) // the key; create makes one when there is none

	mu   sync.Mutex
	aead cipher.AEAD // kept: every reconnect loads and stores the session
	why  error       // the session could not be sealed; not tried again in this run
}

func (s *sealedSession) path(name string) string { return filepath.Join(s.dir, name) }

// unsealed says why the session is still in the open file (nil: it is not, or there is no Keychain here).
func (s *sealedSession) unsealed() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.why
}

func (s *sealedSession) LoadSession(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(plainFile))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if len(data) > 0 {
		s.why = s.seal(ctx, data)
		return data, nil
	}
	data, err = os.ReadFile(s.path(sealedFile))
	if os.IsNotExist(err) {
		return nil, session.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// Never "not found" from here on: that would sign in again and overwrite a session that may still be good.
	a, err := s.cipher(ctx, false)
	if err != nil {
		return nil, fmt.Errorf("không lấy được khoá mở phiên đăng nhập: %w\nMở khoá Keychain rồi chạy lại, hoặc xoá %s để đăng nhập lại", err, s.path(sealedFile))
	}
	if data, err = a.Open(nil, nil, data, []byte(sealMark)); err != nil {
		return nil, fmt.Errorf("khoá trong Keychain không mở được %s; xoá file này để đăng nhập lại", s.path(sealedFile))
	}
	return data, nil
}

func (s *sealedSession) StoreSession(ctx context.Context, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.why = s.seal(ctx, data); s.why != nil {
		return os.WriteFile(s.path(plainFile), data, 0o600)
	}
	return nil
}

// seal writes the encrypted file, checks that it opens, and only then removes the open one.
func (s *sealedSession) seal(ctx context.Context, data []byte) error {
	if s.why != nil {
		return s.why
	}
	a, err := s.cipher(ctx, true)
	if err != nil {
		return err
	}
	if err := writeSynced(s.path(sealedFile), a.Seal(nil, nil, data, []byte(sealMark))); err != nil {
		return err
	}
	back, err := os.ReadFile(s.path(sealedFile))
	if err != nil {
		return err
	}
	if back, err = a.Open(nil, nil, back, []byte(sealMark)); err != nil || !bytes.Equal(back, data) {
		return errors.New("ghi " + sealedFile + " bị hỏng")
	}
	if err := os.Remove(s.path(plainFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *sealedSession) cipher(ctx context.Context, create bool) (cipher.AEAD, error) {
	if s.aead != nil {
		return s.aead, nil
	}
	key, err := s.ask(ctx, create)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s.aead, err = cipher.NewGCMWithRandomNonce(block)
	return s.aead, err
}

// writeSynced replaces a file in one step, on the disk before the rename: what it replaces may be deleted next.
func writeSynced(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// macKey is the key in the user's own Keychain.
func macKey(ctx context.Context, create bool) ([]byte, error) { return keyFrom(ctx, "", create) }

// keyFrom reads the key from a Keychain file ("" = the default one).
func keyFrom(ctx context.Context, chain string, create bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, keyWait)
	defer cancel()
	key, err := findKey(ctx, chain)
	if !create || !errors.Is(err, errNoKey) {
		return key, err
	}
	key = make([]byte, keySize)
	_, _ = rand.Read(key) // never fails (crypto/rand)
	add := fmt.Sprintf("add-generic-password -s %s -a %s -w %s", keyService, keyAccount, hex.EncodeToString(key))
	if chain != "" {
		add += fmt.Sprintf(" %q", chain)
	}
	cmd := exec.CommandContext(ctx, securityTool, "-i")
	cmd.Stdin = strings.NewReader(add + "\n") // not as arguments: those are visible to every process
	if err := cmd.Run(); err != nil {         // its output is left out: the tool repeats what it was given
		return nil, fmt.Errorf("không ghi được khoá vào Keychain: %w", err)
	}
	if key, err = findKey(ctx, chain); err != nil { // the tool reports success even when nothing was added
		return nil, fmt.Errorf("không ghi được khoá vào Keychain: %v", err)
	}
	return key, nil
}

func findKey(ctx context.Context, chain string) ([]byte, error) {
	args := []string{"find-generic-password", "-s", keyService, "-a", keyAccount, "-w"}
	if chain != "" {
		args = append(args, chain)
	}
	out, err := exec.CommandContext(ctx, securityTool, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == keyNotFound {
		return nil, errNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("không đọc được Keychain: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(out)))
	if err != nil || len(key) != keySize {
		return nil, errors.New("khoá \"" + keyService + "\" trong Keychain không đúng dạng")
	}
	return key, nil
}
