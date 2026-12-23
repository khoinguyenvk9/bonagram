package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

// marksModel is a chat with Đạt holding, oldest first: 1 a photo of Đạt, 2 and 3 texts of Đạt, 4 and 5 our own,
// 6 an event, 7 a deleted message; 5 is highlighted.
func marksModel(t *testing.T) *actionModel {
	t.Helper()
	a := newActionModel(t)
	now := time.Now()
	of := func(id int, from, text string, media tg.MessageMediaClass) line {
		return line{id: id, from: from, sender: "u1", out: from == "Bạn", text: text, at: now, msg: &tg.Message{ID: id, Message: text, Media: media, Out: from == "Bạn"}}
	}
	photo := of(1, "Đạt", "", &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 1}})
	photo.text = "[ảnh]"
	event := line{id: 6, from: "Đạt", sender: "u1", text: "[đã đổi tên]", at: now, event: true}
	gone := of(7, "Đạt", "nhầm", nil)
	gone.gone = true
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{photo, of(2, "Đạt", "hai", nil), of(3, "Đạt", "ba", nil), of(4, "Bạn", "bốn", nil), of(5, "Bạn", "năm", nil), event, gone}})
	a.selectMsg(t, 5)
	return a
}

// mark highlights each message and presses the space bar.
func (a *actionModel) mark(t *testing.T, ids ...int) {
	t.Helper()
	for _, id := range ids {
		a.selectMsg(t, id)
		a.runNow(a.key(" "))
	}
}

// markedIDs are the messages drawn as marked, in the order they are on screen.
func (a *actionModel) markedIDs() []int {
	var out []int
	for _, l := range a.m().markedLines() {
		out = append(out, l.id)
	}
	return out
}

// clickMsg clicks the first row of message id.
func (a *actionModel) clickMsg(t *testing.T, id int) tea.Cmd {
	t.Helper()
	m := a.m()
	return clickAt(a.send, m.side+1+m.vp.Width-3, msgRow(t, m, id))
}

func TestForwardSeveralMessages(t *testing.T) {
	a := marksModel(t)
	a.mark(t, 5, 1, 3, 2, 2) // 2 twice: marked and unmarked again
	if got := a.markedIDs(); !slices.Equal(got, []int{1, 3, 5}) {
		t.Fatalf("marked %v", got)
	}
	m, v := a.m(), plainView(a.m())
	for _, id := range []int{1, 2, 3, 4, 5} {
		row := []rune(strings.Split(v, "\n")[m.msgY()+m.lineAt[id-1]-m.vp.YOffset])
		if got, want := row[m.side+1] == '✓', id%2 == 1; got != want {
			t.Fatalf("message %d drawn as marked: %v, want %v\n%s", id, got, want, v)
		}
	}
	if !strings.Contains(v, "chuyển tiếp 3 tin") {
		t.Fatalf("the hint row does not say how many:\n%s", v)
	}
	frameOK(t, *a.m())

	a.key("f")
	if v := plainView(a.m()); !strings.Contains(v, "Chuyển tiếp 3 tin tới") {
		t.Fatalf("the popup does not say how many:\n%s", v)
	}
	a.send(esc) // changed my mind about the chat: the marks are kept
	if got := a.markedIDs(); a.m().fw != nil || len(got) != 3 {
		t.Fatalf("Esc in the popup lost the marks: %v", got)
	}

	a.key("f")
	a.key("lan")
	a.send(enter)
	a.runNow(a.send(enter))
	got := asked[*tg.MessagesForwardMessagesRequest](a.rec)
	if len(got) != 1 || !slices.Equal(got[0].ID, []int{1, 3, 5}) {
		t.Fatalf("one request, oldest first: %+v", got)
	}
	if r := got[0].RandomID; len(r) != 3 || r[0] == r[1] || r[1] == r[2] {
		t.Fatalf("each message needs its own random id: %v", r)
	}
	if m := a.m(); len(m.marked) != 0 || !strings.Contains(m.toast, "3 tin tới Lan") {
		t.Fatalf("marks %v, notice %q", m.marked, m.toast)
	}
}

// Deleting is for everybody, so messages of others are left alone, and the question says so.
func TestDeleteSeveralMessages(t *testing.T) {
	a := marksModel(t)
	a.mark(t, 3, 4, 5)
	a.key("d")
	if q := a.m().barText(); !strings.Contains(q, "Xoá 2 tin") || !strings.Contains(q, "1 tin của người khác") {
		t.Fatalf("question: %q", q)
	}
	a.key("n")
	if len(asked[*tg.MessagesDeleteMessagesRequest](a.rec)) != 0 || len(a.markedIDs()) != 3 {
		t.Fatal("any other key keeps the messages and the marks")
	}
	a.key("d")
	a.runNow(a.key("y"))
	got := asked[*tg.MessagesDeleteMessagesRequest](a.rec)
	if len(got) != 1 || !slices.Equal(got[0].ID, []int{4, 5}) {
		t.Fatalf("only our own: %+v", got)
	}
	var left []int
	for _, l := range a.m().lines() {
		left = append(left, l.id)
	}
	if !slices.Equal(left, []int{1, 2, 3, 6, 7}) || len(a.markedIDs()) != 0 || !strings.Contains(a.m().toast, "Đã xoá 2 tin") {
		t.Fatalf("left %v, marked %v, notice %q", left, a.markedIDs(), a.m().toast)
	}

	a.mark(t, 2, 3)
	a.runNow(a.key("d"))
	if a.m().prompt != "" || !strings.Contains(a.m().toast, "Chỉ xoá được tin của bạn") {
		t.Fatalf("nothing of ours: no question, but %q %q", a.m().prompt, a.m().toast)
	}
}

func TestCopySeveralMessages(t *testing.T) {
	var got string
	old := clipboard
	clipboard = func(s string) { got = s }
	defer func() { clipboard = old }()

	a := marksModel(t)
	a.mark(t, 1, 3, 2)
	a.runNow(a.key("c"))
	if got != "[ảnh]\nhai\nba" {
		t.Fatalf("one sender: the texts alone, got %q", got)
	}
	a.mark(t, 3, 4)
	a.runNow(a.key("c"))
	if got != "Đạt: ba\nBạn: bốn" {
		t.Fatalf("several senders: who said what, got %q", got)
	}
}

// Events, deleted messages and messages on their way cannot be forwarded or deleted: not marked either.
func TestWhatCannotBeMarked(t *testing.T) {
	a := marksModel(t)
	a.mark(t, 6, 7)
	if got := a.markedIDs(); len(got) != 0 || a.m().toast == "" {
		t.Fatalf("marked %v, notice %q", got, a.m().toast)
	}
	a.mark(t, 2, 3)
	a.send(delMsg{ids: []int{2}}) // deleted by Đạt meanwhile
	if got := a.markedIDs(); !slices.Equal(got, []int{3}) {
		t.Fatalf("a deleted message is still marked: %v", got)
	}

	m := a.m()
	m.marked = map[int]bool{}
	for i := range markMax {
		m.marked[1000+i] = true
	}
	a.set(m)
	a.mark(t, 3)
	if m := a.m(); m.marked[3] || !strings.Contains(m.toast, "100") {
		t.Fatalf("over Telegram's limit: %q", m.toast)
	}
}

// Marks belong to what is on screen: they end with selecting, and Esc drops them before it leaves.
func TestMarksEnd(t *testing.T) {
	a := marksModel(t)
	a.mark(t, 2, 3)
	a.send(esc)
	if m := a.m(); len(m.marked) != 0 || !m.browse {
		t.Fatalf("the first Esc drops the marks only: %v browse=%v", m.marked, m.browse)
	}
	for name, leave := range map[string]func(){
		"another chat":    func() { a.send(tea.KeyMsg{Type: tea.KeyCtrlN}) },
		"the message box": func() { m := a.m(); clickAt(a.send, m.side+10, m.h-3) },
		"a reply":         func() { a.send(tea.KeyMsg{Type: tea.KeyCtrlR}) },
	} {
		a = marksModel(t)
		a.mark(t, 2, 3)
		leave()
		if m := a.m(); len(m.marked) != 0 || strings.Contains(plainView(m), "chuyển tiếp 2 tin") {
			t.Fatalf("%s: still marked %v", name, m.marked)
		}
	}
}

// With the mouse: "Chọn" in the menu marks the first, then clicks mark and unmark; nothing opens meanwhile.
func TestMarkWithTheMouse(t *testing.T) {
	opened := ""
	old := openURL
	openURL = func(u string) error { opened = u; return nil }
	defer func() { openURL = old }()

	a := marksModel(t)
	rightClick(t, a, 2)
	clickItem(t, a, "Chọn")
	a.runNow(a.clickMsg(t, 1)) // a photo
	a.runNow(a.clickMsg(t, 4))
	a.runNow(a.clickMsg(t, 2))
	m := a.m()
	if got := a.markedIDs(); !slices.Equal(got, []int{1, 4}) || m.viewer != nil || m.note != "" || opened != "" {
		t.Fatalf("marked %v, viewer %v, note %q", got, m.viewer != nil, m.note)
	}

	rightClick(t, a, 3)
	if got := strings.Join(labels(a.m().menu.items), "|"); !strings.Contains(got, "Chuyển tiếp 2 tin") || !strings.Contains(got, "Chép 2 tin") ||
		!strings.Contains(got, "Xoá 1 tin của bạn") || strings.Contains(got, "Trả lời") {
		t.Fatalf("the menu acts on what is marked: %s", got)
	}
	clickItem(t, a, "Xoá")
	if len(asked[*tg.MessagesDeleteMessagesRequest](a.rec)) != 0 {
		t.Fatal("deleted without asking")
	}
	clickItem(t, a, "Xoá với mọi người")
	if got := asked[*tg.MessagesDeleteMessagesRequest](a.rec); len(got) != 1 || !slices.Equal(got[0].ID, []int{4}) {
		t.Fatalf("delete from the menu: %+v", got)
	}

	a.mark(t, 2, 3)
	rightClick(t, a, 3)
	clickItem(t, a, "Bỏ chọn")
	if len(a.markedIDs()) != 0 {
		t.Fatal("Bỏ chọn drops the marks")
	}
	if !strings.Contains(ansi.Strip(a.mm.View()), "chọn nhiều") {
		t.Fatal("the hint row does not tell about the space bar")
	}
}

// The answer to a delete comes after the chat was left and its messages dropped: the chat must load again, not
// count as an empty one.
func TestDeleteAnsweredAfterTheViewIsGone(t *testing.T) {
	a := marksModel(t)
	m := a.m()
	delete(m.msgs, "u1")
	a.set(m)
	a.send(actMsg{kind: "delete", mk: "u1", ids: []int{4, 5}})
	if _, cached := a.m().msgs["u1"]; cached {
		t.Fatal("a chat that is not loaded now counts as loaded and empty")
	}
}

// Marking one more message while "delete these?" is asked drops the question: it was about other messages.
func TestMarkingDropsTheDeleteQuestion(t *testing.T) {
	a := marksModel(t)
	a.mark(t, 4)
	a.key("d")
	a.runNow(a.clickMsg(t, 5))
	if m := a.m(); m.prompt != "" || len(m.del) != 0 {
		t.Fatalf("still asking %q", m.prompt)
	}
	a.runNow(a.key("y"))
	if len(asked[*tg.MessagesDeleteMessagesRequest](a.rec)) != 0 || len(a.markedIDs()) != 2 {
		t.Fatal("deleted without a question on screen")
	}
}
