package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

func TestSearchMessagesAndJump(t *testing.T) {
	a := newActionModel(t)
	a.rec.users = []tg.UserClass{&tg.User{ID: 1, FirstName: "Đạt"}}
	a.rec.msgs = []tg.MessageClass{&tg.Message{ID: 70, Message: "hẹn họp thứ hai nhé", Date: int(time.Now().Unix()),
		FromID: &tg.PeerUser{UserID: 1}, PeerID: &tg.PeerUser{UserID: 1}}}
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leave browsing
	a.send(tea.KeyMsg{Type: tea.KeyCtrlF})
	if m := a.m(); m.ms == nil || !strings.Contains(plainView(m), "Tìm trong Đạt…") || m.in.Focused() {
		t.Fatalf("Ctrl+F should open the search field in the header:\n%s", plainView(a.m()))
	}
	a.typeText("họp")
	a.runAll(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
	req, ok := a.rec.last(t).(*tg.MessagesSearchRequest)
	if !ok || req.Q != "họp" || req.Limit != searchLimit {
		t.Fatalf("the server should be asked to search: %+v", a.rec.last(t))
	}
	if v := plainView(a.m()); !strings.Contains(v, "Đạt: hẹn họp thứ hai nhé") || !strings.Contains(v, "1 kết quả") || a.m().barText() != "" {
		t.Fatalf("the result should be listed:\n%s\nbar=%q", v, a.m().barText())
	}
	if !strings.Contains(a.mm.View(), inkB(cAccent, "họp")) {
		t.Fatal("the match should be highlighted")
	}
	a.runAll(a.send(tea.KeyMsg{Type: tea.KeyEnter})) // open it
	h, ok := a.rec.last(t).(*tg.MessagesGetHistoryRequest)
	if !ok || h.OffsetID != 70 || h.AddOffset != -aroundBefore {
		t.Fatalf("the messages around it should be loaded: %+v", a.rec.last(t))
	}
	m := a.m()
	if m.ms != nil || !m.browse || m.lines()[m.bsel].id != 70 || !m.detached["u1"] {
		t.Fatalf("the result should be highlighted in an old stretch: ms=%v browse=%v detached=%v", m.ms, m.browse, m.detached)
	}
	if !strings.Contains(m.barText(), "Đang xem tin cũ") {
		t.Fatalf("the bar should say so: %q", m.barText())
	}
	// a new message does not join the old stretch
	n := len(m.lines())
	a.send(newMsg{key: "u1", title: "Đạt", line: line{id: 99, from: "Đạt", sender: "u1", text: "mới", at: time.Now()}})
	if len(a.m().lines()) != n {
		t.Fatal("a live message must not be appended to an old stretch")
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leave browsing
	a.runAll(a.send(tea.KeyMsg{Type: tea.KeyEsc}))
	if a.m().detached["u1"] || a.m().barText() != "" {
		t.Fatal("Esc should go back to the latest messages")
	}
}

func TestSearchEscapeRestoresDraft(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	m := a.m()
	m.in.SetValue("nháp dở")
	a.set(m)
	a.send(tea.KeyMsg{Type: tea.KeyCtrlF})
	a.typeText("abc")
	if m = a.m(); m.in.Value() != "nháp dở" || m.ms.q.Value() != "abc" || !strings.Contains(plainView(m), "nháp dở") {
		t.Fatalf("the query has its own field, the draft stays in the box: draft=%q query=%q", m.in.Value(), m.ms.q.Value())
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	if m = a.m(); m.ms != nil || m.in.Value() != "nháp dở" || !m.in.Focused() || a.rec.count() != 0 {
		t.Fatalf("draft=%q ms=%v requests=%d", m.in.Value(), m.ms, a.rec.count())
	}
}

// The match is past byte 20 but not past rune 20 (accented Vietnamese): cutting the start must not panic.
func TestSearchResultCutVietnamese(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlF})
	for _, text := range []string{"Đường đến trường hôm nay họp", "İİİİİİİİİİİİİİİİİİİİİİİİ họp", strings.Repeat("ạ", 30) + " họp"} {
		a.send(searchMsg{seq: a.m().ms.seq, q: "họp", lines: []line{{id: 1, from: "Đạt", text: text, at: time.Now()}}})
		if v := plainView(a.m()); !strings.Contains(v, "họp") {
			t.Fatalf("the match should be shown for %q:\n%s", text, v)
		}
	}
}

func TestMatchAt(t *testing.T) {
	for _, c := range []struct {
		s, q string
		want [2]int
	}{
		{"hẹn họp thứ hai", "họp", [2]int{4, 7}},
		{"hẹn HỌP nhé", "hop", [2]int{4, 7}},
		{"Đi đâu", "di", [2]int{0, 2}},
		{"ho\u0323p xong", "hop", [2]int{0, 4}}, // a combining mark stays with its letter
		{"abc", "x", [2]int{-1, -1}},
		{"abc", "", [2]int{-1, -1}},
	} {
		if got := matchAt(c.s, c.q); got != c.want {
			t.Errorf("matchAt(%q, %q) = %v, want %v", c.s, c.q, got, c.want)
		}
	}
}
