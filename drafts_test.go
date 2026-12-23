package main

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDraftsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), draftsFile)
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.typeText("viết dở")
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN}) // the other chat
	a.typeText("cho Lan")
	if err := a.m().saveDrafts(path); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("what the user wrote is theirs only: %v %v", st, err)
	}

	b := newActionModel(t) // the next start; it opens Đạt
	b.send(tea.KeyMsg{Type: tea.KeyEsc})
	b.m2(func(m *model) tea.Cmd { m.drafts = loadDrafts(path); return nil })
	b.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	if got := b.m().in.Value(); got != "cho Lan" {
		t.Fatalf("draft of Lan: %q", got)
	}

	// sent or emptied: nothing is left behind
	b.m2(func(m *model) tea.Cmd { m.drafts = map[string]string{}; m.in.SetValue(""); return nil })
	if err := b.m().saveDrafts(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an old draft file would bring back text already sent")
	}
}

// Quitting while editing a message keeps what was being typed before, not the edited message.
func TestQuitWhileEditingKeepsTheDraft(t *testing.T) {
	path := filepath.Join(t.TempDir(), draftsFile)
	a := newActionModel(t)
	a.m2(func(m *model) tea.Cmd { m.in.SetValue("nháp"); return nil })
	a.selectMsg(t, 5)
	a.key("e")
	if err := a.m().saveDrafts(path); err != nil {
		t.Fatal(err)
	}
	if got := loadDrafts(path); !maps.Equal(got, map[string]string{"u1#0": "nháp"}) {
		t.Fatalf("drafts %v", got)
	}
}

func TestBrokenDraftFileIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), draftsFile)
	for _, s := range []string{"", "{", "null", `["a"]`} {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadDrafts(path); got == nil || len(got) != 0 {
			t.Fatalf("%q gave %v", s, got)
		}
	}
	if got := loadDrafts(filepath.Join(t.TempDir(), "none")); got == nil {
		t.Fatal("the map is written to later: it must not be nil")
	}
}
