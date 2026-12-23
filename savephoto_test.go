package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

// A photo has no file name and is only fetched into the hidden cache: "Lưu ảnh" puts it in Downloads, named
// after the time it was sent, once however often it is asked.
func TestSavePhotoFromTheMenu(t *testing.T) {
	home := homeIn(t)
	at := time.Date(2026, 12, 22, 15, 30, 45, 0, time.Local)
	msg := &tg.Message{ID: 5, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 77, Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{Type: "y", W: 10, H: 10}}}}}
	a := newActionModel(t)
	a.rec.file = []byte("jpeg-bytes")
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 5, from: "Đạt", sender: "u1", text: "[ảnh]", at: at, msg: msg}}})

	want := filepath.Join(home, "Downloads", "photo-2026-12-22-153045.jpg")
	for range 2 {
		var save tea.Cmd
		m := a.m()
		for _, it := range m.menuFor(m.lines()[0]) {
			if it.label == "Lưu ảnh" {
				save = it.run(m)
			}
		}
		if save == nil {
			t.Fatal("the menu of a photo has no Lưu ảnh")
		}
		a.set(m)
		a.run(save)
		if b, err := os.ReadFile(want); err != nil || string(b) != "jpeg-bytes" {
			t.Fatalf("the photo should be in Downloads: %v %q", err, b)
		}
		if m := a.m(); m.err != "" || m.note != "" || !strings.Contains(m.toast, want) {
			t.Fatalf("err=%q note=%q toast=%q", m.err, m.note, m.toast)
		}
	}
	if all, _ := filepath.Glob(filepath.Join(home, "Downloads", "*")); len(all) != 1 {
		t.Fatalf("saved twice: %v", all)
	}
}

// S in the viewer saves the picture being looked at, and says so there (the title row is covered).
func TestSavePhotoFromTheViewer(t *testing.T) {
	home := homeIn(t)
	src := filepath.Join(t.TempDir(), "p77-y.jpg")
	if err := os.WriteFile(src, []byte("jpeg-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newActionModel(t)
	a.send(viewMsg{viewer{pic: picture{rows: []string{"██"}}, path: src, title: "t", name: "photo-a.jpg"}})
	a.run(a.key("s"))
	want := filepath.Join(home, "Downloads", "photo-a.jpg")
	if b, err := os.ReadFile(want); err != nil || string(b) != "jpeg-bytes" {
		t.Fatalf("the photo should be in Downloads: %v %q", err, b)
	}
	if v := a.m().View(); !strings.Contains(v, "Đã lưu") {
		t.Fatal("the viewer does not say the photo was saved")
	}

	// a picture that was sent as a file is in Downloads already: no second copy
	a.send(viewMsg{viewer{pic: picture{rows: []string{"██"}}, path: want, title: "t", name: "other.jpg"}})
	a.run(a.key("s"))
	if all, _ := filepath.Glob(filepath.Join(home, "Downloads", "*")); len(all) != 1 {
		t.Fatalf("copied again: %v", all)
	}
}

// BONAGRAM_DOWNLOADS moves everything the app saves (files and photos) into one folder of the user's choice.
func TestDownloadsFolderSetting(t *testing.T) {
	home := homeIn(t)
	for env, want := range map[string]string{"": "", "~/Telegram": filepath.Join(home, "Telegram"), "tg": "", filepath.Join(home, "a", "b"): filepath.Join(home, "a", "b")} {
		t.Setenv("BONAGRAM_DOWNLOADS", env)
		if got := loadConfig().downloads; got != want {
			t.Errorf("BONAGRAM_DOWNLOADS=%q: %q, want %q", env, got, want)
		}
	}
	downloadsTo = filepath.Join(home, "a", "b")
	defer func() { downloadsTo = "" }()
	src := filepath.Join(t.TempDir(), "p.jpg")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := keepPhoto(src, "photo-a.jpg"); err != nil || got != filepath.Join(home, "a", "b", "photo-a.jpg") || fileMissing(got) {
		t.Fatalf("saved to %q: %v", got, err)
	}
}
