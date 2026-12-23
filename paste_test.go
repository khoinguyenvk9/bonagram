package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// dropText is what the terminal types for a dropped file: spaces escaped on macOS/Linux, quoted on Windows
// (where the backslash separates folders).
func dropText(p string) string {
	if runtime.GOOS == "windows" {
		return `"` + p + `"`
	}
	return strings.ReplaceAll(p, " ", `\ `)
}

func TestDroppedFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "Ảnh chụp 1.png"), filepath.Join(dir, "b.pdf")
	os.WriteFile(a, []byte("x"), 0o600)
	os.WriteFile(b, []byte("y"), 0o600)
	esc := dropText(a)
	for in, want := range map[string]int{
		esc:                    1, // Ghostty, iTerm2, Terminal.app: spaces escaped
		"'" + a + "' " + b:     2, // quoted, several files
		a:                      1, // spaces not escaped at all
		esc + "\n":             1,
		"xin chào":             0,
		"b.pdf":                0, // relative: typed as text even if it exists
		a + " " + dir + "/nop": 0, // one missing: all of it is text
		dir:                    0, // a folder
	} {
		if got := droppedFiles(in); len(got) != want {
			t.Errorf("droppedFiles(%q) = %q, want %d files", in, got, want)
		}
	}
}

func TestDropAndPasteStageFiles(t *testing.T) {
	a := newActionModel(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "shot one.png")
	os.WriteFile(f, []byte("x"), 0o600)
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leave browse
	for _, r := range "chú thích" {
		a.key(string(r))
	}
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(dropText(f))})
	m := a.m()
	if len(m.attach) != 1 || m.attach[0] != f || m.in.Value() != "chú thích" || a.rec.count() != 0 {
		t.Fatalf("a dropped file is staged and the caption kept: %q %q", m.attach, m.in.Value())
	}
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(" ok")})
	if m = a.m(); m.in.Value() != "chú thích ok" || len(m.attach) != 1 {
		t.Fatalf("pasted text is typed: %q", m.in.Value())
	}

	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // drops the attachment (one more Esc would close the chat)
	m = a.m()
	m.in.SetValue(f) // typed, not pasted: Enter attaches instead of sending the path
	a.set(m)
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	if m = a.m(); len(m.attach) != 1 || m.in.Value() != "" || a.rec.count() != 0 {
		t.Fatalf("Enter on a bare path stages it: %q %q", m.attach, m.in.Value())
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	g := filepath.Join(dir, "anh.png")
	os.WriteFile(g, []byte("\x89PNG\r\n\x1a\nxx"), 0o600)
	a.send(clipMsg{path: g})
	if m = a.m(); len(m.attach) != 1 || m.attach[0] != g {
		t.Fatalf("Ctrl+V stages the clipboard picture: %q", m.attach)
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(clipMsg{err: errNoImage})
	if m = a.m(); m.attach != nil || !strings.Contains(m.toast, "không có ảnh") {
		t.Fatalf("no picture: a toast, nothing staged (toast %q)", m.toast)
	}
	if !isPNG(g) || isPNG(f) {
		t.Fatal("isPNG checks the signature")
	}
}

func TestKeepTempCopiesScreenshot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS screenshot folders; keepTemp looks for /TemporaryItems/")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	src := filepath.Join(t.TempDir(), "TemporaryItems", "NSIRD_screencaptureui_x", "Screenshot 1.png")
	os.MkdirAll(filepath.Dir(src), 0o700)
	os.WriteFile(src, []byte("png"), 0o600)
	got := droppedFiles(src)
	if len(got) != 1 || got[0] == src || filepath.Base(got[0]) != "Screenshot 1.png" {
		t.Fatalf("a temporary screenshot is copied, keeping its name: %q", got)
	}
	os.Remove(src)
	if b, err := os.ReadFile(got[0]); err != nil || string(b) != "png" {
		t.Fatal("the copy outlives the temporary file")
	}
}
