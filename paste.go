package main

// Attaching without the file dialog: Ctrl+V takes the picture on the clipboard (a screenshot copied with
// ⌃⇧⌘4), and files dragged onto the terminal, which the terminal types as their paths, are attached instead
// of written into the message. Both only stage the files, like [Tệp]: Enter sends them with the caption.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type clipMsg struct {
	path string
	err  error
}

var errNoImage = errors.New("Clipboard không có ảnh (chụp vào clipboard: ⌃⇧⌘4)")

const pasteKeep = 24 * time.Hour // pasted and copied pictures are deleted after this

// pasteDir is the cache folder of pasted pictures and of dropped files copied out of temporary folders;
// files older than pasteKeep are removed on the way.
func pasteDir() (string, error) {
	dir, err := cacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "paste")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	old, _ := os.ReadDir(dir)
	for _, e := range old {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > pasteKeep {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	return dir, nil
}

func (m *model) pasteImageCmd() tea.Cmd {
	if m.curChat() == nil || m.edit != nil {
		return nil
	}
	ctx := m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		p, err := clipImage(ctx)
		return clipMsg{p, err}
	}
}

// clipImage saves the picture on the clipboard as a PNG file and returns its path.
func clipImage(ctx context.Context) (string, error) {
	dir, err := pasteDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "anh-"+time.Now().Format("20060102-150405")+".png")
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin": // the path goes in as an argument, never into the script text
		cmd = exec.CommandContext(ctx, "osascript",
			"-e", "on run argv",
			"-e", "set f to open for access (POSIX file (item 1 of argv)) with write permission",
			"-e", "write (the clipboard as «class PNGf») to f",
			"-e", "close access f",
			"-e", "end run", path)
	case "windows":
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-STA", "-Command",
			"Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $i=[Windows.Forms.Clipboard]::GetImage(); if(-not $i){exit 1}; $i.Save($env:BONAGRAM_PASTE,[Drawing.Imaging.ImageFormat]::Png)")
		cmd.Env = append(os.Environ(), "BONAGRAM_PASTE="+path)
	default:
		args := []string{"wl-paste", "--no-newline", "--type", "image/png"}
		if os.Getenv("WAYLAND_DISPLAY") == "" {
			args = []string{"xclip", "-selection", "clipboard", "-target", "image/png", "-out"}
		}
		f, err := os.Create(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		cmd = exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdout = f
	}
	if err := cmd.Run(); err != nil || !isPNG(path) {
		os.Remove(path)
		return "", errNoImage
	}
	return path, nil
}

// isPNG tells whether the file starts with the PNG signature (a tool may write text or nothing).
func isPNG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 8)
	_, err = io.ReadFull(f, head)
	return err == nil && bytes.Equal(head, []byte("\x89PNG\r\n\x1a\n"))
}

// droppedFiles is the files a paste names when that is all it holds: what the terminal types for files
// dragged onto it (absolute paths, quoted or with escaped spaces). nil for any other text, so pasting words
// or a relative name that happens to exist still types it.
func droppedFiles(s string) []string {
	s = strings.TrimSpace(s)
	cands := tokens(s)
	if one := shellPath(s); one != "" { // a single path whose spaces the terminal did not escape
		if _, err := checkFile(one); err == nil {
			cands = []string{one}
		}
	}
	var out []string
	for _, t := range cands {
		p := shellPath(t)
		if !filepath.IsAbs(p) {
			return nil
		}
		if _, err := checkFile(p); err != nil {
			return nil
		}
		out = append(out, keepTemp(p))
	}
	return out
}

// keepTemp copies a file out of a temporary folder (a macOS screenshot dragged from its thumbnail lives in
// .../TemporaryItems/ and may be gone by the time Enter sends it); other paths stay as they are.
func keepTemp(p string) string {
	if !strings.Contains(p, "/TemporaryItems/") {
		return p
	}
	dir, err := pasteDir()
	if err != nil {
		return p
	}
	sub, err := os.MkdirTemp(dir, "drop-") // keeps the file's own name, which a photo sent as a file shows
	if err != nil {
		return p
	}
	q := filepath.Join(sub, filepath.Base(p))
	if copyFile(p, q) != nil {
		os.RemoveAll(sub)
		return p
	}
	return q
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
