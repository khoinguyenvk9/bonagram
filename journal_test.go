package main

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

// The journal records others' messages, keeps deletions across restarts, knows edited originals, prunes old
// records and never prunes what was kept.
func TestJournal(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	j, err := openJournal(dir, 7, clock)
	if err != nil {
		t.Fatal(err)
	}
	at := now.Add(-time.Hour)
	ls := []line{
		{id: 10, from: "Đạt", sender: "u1", text: "một", at: at},
		{id: 11, text: "của tôi", out: true, at: at}, // ours: not recorded
		{id: 12, from: "Đạt", sender: "u1", text: "hai", at: at},
		{id: 13, from: "Đạt", sender: "u1", text: "cũ", at: now.AddDate(0, 0, -8)}, // outside the window
	}
	j.loaded("u1", "u99", 0, ls, 0, math.MaxInt)
	j.loaded("c5", "u99", 0, []line{{id: 12, from: "Lan", text: "kênh", at: at}}, 0, math.MaxInt)
	if len(j.seen) != 3 {
		t.Fatalf("seen = %v", j.seen)
	}
	if _, ok := j.orig("u1", line{id: 10, text: "một"}); ok {
		t.Fatal("unchanged text has no original")
	}
	if o, ok := j.orig("u1", line{id: 10, text: "một (sửa)"}); !ok || o != "một" {
		t.Fatalf("orig = %q %v", o, ok)
	}
	j.deleted("", []int{12}) // private chat: id alone, never the channel's 12
	if _, ok := j.gone[jkey{"c5", 12}]; ok || len(j.gone) != 1 {
		t.Fatalf("gone = %v", j.gone)
	}
	if err := j.keepMsg("u1", 10); err != nil || j.canKeep("u1", 10) {
		t.Fatal("keep failed")
	}
	j.close()

	// a week later: the history is pruned, the kept message stays and still knows its original
	now = now.AddDate(0, 0, 8)
	j2, err := openJournal(dir, 7, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer j2.close()
	if len(j2.seen) != 1 || len(j2.gone) != 0 {
		t.Fatalf("after prune: seen %v gone %v", j2.seen, j2.gone)
	}
	if o, ok := j2.orig("u1", line{id: 10, text: "đã sửa"}); !ok || o != "một" {
		t.Fatalf("kept orig = %q %v", o, ok)
	}

	// next day (before pruning): the deleted message comes back between loaded ones
	now = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	j3, _ := openJournal(t.TempDir(), 7, clock)
	defer j3.close()
	j3.loaded("u1", "", 0, []line{{id: 20, text: "a", at: now}, {id: 21, text: "b", at: now}, {id: 22, text: "c", at: now}}, 0, math.MaxInt)
	j3.deleted("", []int{21})
	got := j3.loaded("u1", "", 0, []line{{id: 20, text: "a", at: now}, {id: 22, text: "c", at: now}}, 20, math.MaxInt)
	if len(got) != 3 || got[1].id != 21 || !got[1].gone || got[1].text != "b" {
		t.Fatalf("splice = %+v", got)
	}
	if got := j3.loaded("u1", "", 0, []line{{id: 22, text: "c", at: now}}, 22, math.MaxInt); len(got) != 1 {
		t.Fatal("a deleted message below the page stays out")
	}
	if j, err := openJournal(dir, 0, clock); j != nil || err != nil {
		t.Fatal("BONAGRAM_KEEP=0 turns it off")
	}
	if fi, _ := os.Stat(filepath.Join(dir, "history.jsonl")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 { // no Unix modes there
		t.Fatal("history must be private")
	}
}

// A deleted message stays on screen marked "đã xoá"; an edited one says "đã sửa".
func TestDeletedAndEditedMarks(t *testing.T) {
	var mm tea.Model = newTestModel(t)
	send := func(msg tea.Msg) { mm, _ = mm.Update(msg) }
	send(tea.WindowSizeMsg{Width: 110, Height: 24})
	send(chatsMsg{chats: []chat{{key: "u1", title: "Đạt", peer: &tg.InputPeerUser{UserID: 1}}}})
	send(tea.KeyMsg{Type: tea.KeyCtrlN})
	now := time.Now()
	send(histMsg{mk: "u1", key: "u1", lines: []line{
		{id: 5, from: "Đạt", sender: "u1", text: "xin chào", at: now},
		{id: 6, from: "Đạt", sender: "u1", text: "sửa rồi", at: now, msg: &tg.Message{ID: 6, Message: "sửa rồi", EditDate: 1}},
	}})
	v := ansi.Strip(mm.View())
	if !strings.Contains(v, "đã sửa") || strings.Contains(v, "đã xoá") {
		t.Fatalf("edited mark:\n%s", v)
	}
	send(delMsg{ids: []int{5}})
	if v := ansi.Strip(mm.View()); !strings.Contains(v, "xin chào") || !strings.Contains(v, "đã xoá") {
		t.Fatalf("deleted message should stay, marked:\n%s", v)
	}
	send(delMsg{key: "c9", ids: []int{6}}) // another chat's id 6
	if mm.(model).msgs["u1"][1].gone {
		t.Fatal("a channel deletion must not touch a private chat")
	}
}

// The message menu offers the original of an edited message and keeping it; a deleted one only copy and keep.
func TestJournalMenu(t *testing.T) {
	m := newTestModel(t)
	m.jr, _ = openJournal(t.TempDir(), 7, time.Now)
	t.Cleanup(m.jr.close)
	m.chats, m.cur = []chat{{key: "u1", title: "Đạt", peer: &tg.InputPeerUser{UserID: 1}}}, "u1"
	m.jr.loaded("u1", "", 0, []line{{id: 5, from: "Đạt", text: "bản đầu", at: time.Now()}}, 0, 0)
	labels := func(it []menuItem) string {
		var s []string
		for _, i := range it {
			s = append(s, i.label)
		}
		return strings.Join(s, ",")
	}
	got := labels(m.menuFor(line{id: 5, from: "Đạt", text: "bản sau", msg: &tg.Message{ID: 5, EditDate: 1}}))
	if !strings.Contains(got, "Xem bản gốc") || !strings.Contains(got, "Giữ mãi") {
		t.Fatalf("edited menu = %s", got)
	}
	if got := labels(m.menuFor(line{id: 5, text: "bản đầu", gone: true})); got != "Chép tin,Giữ mãi" {
		t.Fatalf("deleted menu = %s", got)
	}
	if got := labels(origRows("bản đầu", nil)); got != "bản đầu" {
		t.Fatalf("rows = %s", got)
	}
}
