package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// BONAGRAM_NOTIFY_PREVIEW=off keeps message text out of desktop notifications, and only out of those.
func TestHiddenNoticePreview(t *testing.T) {
	const secret = "mật khẩu 123"
	for _, hide := range []bool{false, true} {
		m := newTestModel(t)
		m.cfg.hideNotice = hide
		m.focused = false
		m.chats = []chat{{key: "u1", title: "Đạt"}, {key: "c2", title: "Nhóm"}}
		m.msgs["c2"] = []line{{id: 5, text: secret, out: true}}
		for name, ev := range map[string]tea.Msg{
			"private":  newMsg{key: "u1", line: line{id: 1, from: "Đạt", sender: "u1", text: secret, at: time.Now()}},
			"group":    newMsg{key: "c2", line: line{id: 6, from: "Lan", sender: "u7", text: secret, at: time.Now()}},
			"reaction": reactMsg{key: "c2", id: 5, news: []newReact{{"u7", "Lan", "❤"}}},
		} {
			f, err := os.Create(filepath.Join(t.TempDir(), "out"))
			if err != nil {
				t.Fatal(err)
			}
			old := os.Stdout
			os.Stdout = f
			mm, _ := m.Update(ev)
			os.Stdout = old
			f.Close()
			raw, _ := os.ReadFile(f.Name())
			got := string(raw)
			if !strings.Contains(got, "]777;notify;") || strings.Contains(got, secret) == hide {
				t.Errorf("%s, hide=%v: %q", name, hide, got)
			}
			if name != "private" && !strings.Contains(got, "Lan") {
				t.Errorf("%s: the sender must stay: %q", name, got)
			}
			if !strings.Contains(mm.(model).toast, secret) {
				t.Errorf("%s: the notice in the app keeps the text: %q", name, mm.(model).toast)
			}
		}
	}
}
