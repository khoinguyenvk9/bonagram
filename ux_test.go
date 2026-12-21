package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

// manyLines is a chat of n messages from Đạt, ids 1..n, with a reply of ours at the end.
func manyLines(n int) []line {
	var ls []line
	for i := 1; i <= n; i++ {
		ls = append(ls, line{id: i, from: "Đạt", sender: "u1", text: fmt.Sprint("tin ", i), at: time.Now()})
	}
	return append(ls, line{id: n + 1, from: "Bạn", out: true, text: "ok", at: time.Now()})
}

// Ctrl+N only glances: the chat stays unread unless the user stays readDelay; a click reads at once.
func TestStepReadsOnlyAfterStaying(t *testing.T) {
	var mm tea.Model = newTestModel(t)
	send := func(msg tea.Msg) { mm, _ = mm.Update(msg) }
	send(tea.WindowSizeMsg{Width: 120, Height: 30})
	send(chatsMsg{chats: []chat{
		{key: "u1", title: "Đạt", unread: 2, peer: &tg.InputPeerUser{UserID: 1}},
		{key: "u2", title: "Lan", unread: 3, peer: &tg.InputPeerUser{UserID: 2}},
	}})
	send(tea.KeyMsg{Type: tea.KeyCtrlN})
	send(tea.KeyMsg{Type: tea.KeyCtrlN})
	m := mm.(model)
	if m.cur != "u2" || m.chats[0].unread != 2 || m.chats[1].unread != 3 {
		t.Fatalf("stepping through chats must not read them: cur=%s %d %d", m.cur, m.chats[0].unread, m.chats[1].unread)
	}
	send(readLater{"u1", m.lazySeq - 1}) // the timer of the chat already left: nothing
	if mm.(model).chats[0].unread != 2 {
		t.Fatal("a chat left before readDelay stays unread")
	}
	send(readLater{"u2", m.lazySeq})
	if mm.(model).chats[1].unread != 0 {
		t.Fatal("a chat the user stayed in is read")
	}
}

// Opening a chat with unread messages draws "Tin chưa đọc" above the first of them and starts there when
// they do not fit; messages arriving while scrolled up are counted in the bar, which goes at the bottom.
func TestUnreadLineAndNewBelow(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leave browsing
	m := a.m()
	m.leave()
	delete(m.msgs, "u1")
	m.chats[m.index("u1")].unread = 30
	a.set(m)
	a.send(tea.MouseMsg{X: 5, Y: listY0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) // open u1
	if v := plainView(a.m()); !strings.Contains(v, "Đang tải tin nhắn…") {
		t.Fatalf("a chat still loading says so:\n%s", v)
	}
	a.send(histMsg{mk: "u1", key: "u1", lines: manyLines(40)})
	m = a.m()
	if m.newFrom["u1"] != 11 { // 40 from Đạt, 30 unread: from tin 11 (ours does not count)
		t.Fatalf("first unread = %d", m.newFrom["u1"])
	}
	v := plainView(m)
	if !strings.Contains(v, "Tin chưa đọc") || !strings.Contains(v, "tin 11") || strings.Contains(v, "tin 40") {
		t.Fatalf("the view starts at the unread line:\n%s", v)
	}
	frameOK(t, *m)

	a.send(newMsg{key: "u1", title: "Đạt", line: line{id: 50, from: "Đạt", sender: "u1", text: "mới", at: time.Now()}})
	a.send(newMsg{key: "u1", title: "Đạt", line: line{id: 51, from: "Đạt", sender: "u1", text: "mới nữa", at: time.Now()}})
	if v := plainView(a.m()); !strings.Contains(v, "↓ 2 tin mới bên dưới") {
		t.Fatalf("new messages below are counted:\n%s", v)
	}
	frameOK(t, *a.m())
	a.send(tea.KeyMsg{Type: tea.KeyPgDown})
	for i := 0; i < 10 && a.m().below > 0; i++ {
		a.send(tea.KeyMsg{Type: tea.KeyPgDown})
	}
	if m := a.m(); m.below != 0 || strings.Contains(plainView(m), "tin mới bên dưới") {
		t.Fatal("reaching the bottom clears the bar")
	}

	m = a.m() // leaving drops the line: the next open starts at the end
	m.leave()
	if _, ok := m.newFrom["u1"]; ok {
		t.Fatal("the unread line is for one visit only")
	}
}

// Quotes of older messages arrive after the page and fill in only the replies still without one.
func TestQuotesAfterPage(t *testing.T) {
	a := newActionModel(t)
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 7, from: "Đạt", text: "đúng", replyTo: 3, at: time.Now()}}})
	if v := plainView(a.m()); !strings.Contains(v, "trả lời một tin nhắn cũ") {
		t.Fatalf("before the quote comes:\n%s", v)
	}
	a.send(quotesMsg{"u1", map[int]string{3: quoteText("Lan", "câu hỏi cũ")}})
	if v := plainView(a.m()); !strings.Contains(v, "Lan  câu hỏi cũ") {
		t.Fatalf("the quote fills in:\n%s", v)
	}
}

// The hint row keeps whole hints, and ↑ in an empty message box selects the last message.
func TestHintsWholeAndUpBrowses(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	m := a.m()
	for _, w := range []int{20, 37, 60} {
		h := ansi.Strip(m.hints(w))
		if ansi.StringWidth(h) > w || strings.Contains(h, "…") {
			t.Fatalf("hints at %d: %q", w, h)
		}
	}
	a.send(tea.KeyMsg{Type: tea.KeyUp})
	if m := a.m(); !m.browse || m.bsel != len(m.lines())-1 {
		t.Fatalf("↑ in an empty box browses from the last message: browse=%v sel=%d", m.browse, m.bsel)
	}
	if h := ansi.Strip(a.m().hints(40)); !strings.Contains(h, "thoát") {
		t.Fatalf("browsing hints start with the way out: %q", h)
	}
}
