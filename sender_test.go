package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// groupWithSenders is a group with a photo of Hà (9), her follow-up (10), an anonymous admin (11), a deleted
// message of Khôi (12) and one he left (13).
func groupWithSenders(t *testing.T) *actionModel {
	a := newGroupModel(t, "c9", &tg.InputPeerChannel{ChannelID: 9, AccessHash: 1})
	now := time.Now()
	photo := &tg.Message{ID: 9, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 1}}}
	a.send(histMsg{mk: "c9", key: "c9", lines: []line{
		{id: 9, from: "Hà", sender: "u12", text: "[photo]", at: now, msg: photo},
		{id: 10, from: "Hà", sender: "u12", text: "đẹp không", at: now},
		{id: 11, from: "Nhóm", sender: "c9", text: "thông báo", at: now},
		{id: 12, from: "Khôi", sender: "u11", text: "nhầm", at: now, gone: true},
		{id: 13, from: "Khôi", sender: "u11", text: "xin lỗi", at: now},
	}})
	return a
}

func clickName(a *actionModel, i int) tea.Cmd {
	m := a.m()
	e := tea.MouseMsg{X: m.side + 1 + gutter, Y: m.msgY() + m.lineAt[i] - m.vp.YOffset, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	a.run(a.send(e))
	e.Action = tea.MouseActionRelease
	return a.send(e)
}

func TestClickNameOpensPrivateChat(t *testing.T) {
	a := groupWithSenders(t)
	n := a.rec.count()
	cmd := clickName(a, 0)
	if a.rec.count() != n || a.m().viewer != nil {
		t.Fatal("pressing on the name of a photo must not open the photo")
	}
	if !strings.Contains(a.m().note, "Hà") {
		t.Fatalf("says it is opening: %q", a.m().note)
	}
	a.send(cmd())
	req, ok := a.rec.last(t).(*tg.UsersGetUsersRequest)
	if !ok {
		t.Fatalf("request: %T", a.rec.last(t))
	}
	if u := req.ID[0].(*tg.InputUserFromMessage); u.MsgID != 9 || u.UserID != 12 || u.Peer.(*tg.InputPeerChannel).ChannelID != 9 {
		t.Fatalf("looked up through the message: %+v", u)
	}
	m := a.m()
	if c := m.curChat(); m.cur != "u12" || c == nil || c.title != "Hà" || c.peer.(*tg.InputPeerUser).AccessHash != 222 {
		t.Fatalf("the chat with Hà is open: cur=%q", m.cur)
	}
	frameOK(t, *m)

	// now she is in the list: no request needed
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	a.set(func() *model { m := a.m(); m.open(m.index("c9")); return m }())
	n = a.rec.count()
	clickName(a, 0)
	if a.m().cur != "u12" || a.rec.count() != n {
		t.Fatalf("a known person opens at once: cur=%q", a.m().cur)
	}
}

func TestNameHoverAndWhoHasOne(t *testing.T) {
	a := groupWithSenders(t)
	m := a.m()
	var at []int
	for _, l := range m.links {
		at = append(at, l.row)
	}
	if len(at) != 2 || at[0] != m.lineAt[0] || at[1] != m.lineAt[3] {
		t.Fatalf("names of Hà and Khôi only, not the anonymous admin: rows %v, lines at %v", at, m.lineAt)
	}
	a.send(tea.MouseMsg{X: m.side + 1 + gutter, Y: m.msgY() + m.lineAt[0] - m.vp.YOffset, Action: tea.MouseActionMotion, Button: tea.MouseButtonNone})
	if row := a.m().rows[m.lineAt[0]]; !strings.Contains(row, "\x1b[4m") || strings.Contains(row, osc8) {
		t.Fatalf("hover underlines the name, which is no terminal link: %q", row)
	}
	// in a private chat the name leads nowhere
	p := newActionModel(t)
	for _, l := range p.m().links {
		if strings.HasPrefix(l.url, senderURL) {
			t.Fatal("no clickable name in a private chat")
		}
	}
}

func TestWriteToSenderFromMenu(t *testing.T) {
	pick := func(a *actionModel, i int) tea.Cmd {
		m := a.m()
		m.menu = &ctxMenu{x: 50, y: 5, items: m.menuFor(m.lines()[i])}
		for j, it := range m.menu.items {
			if strings.HasPrefix(it.label, "Nhắn riêng cho ") {
				cmd := m.pickMenu(j)
				a.set(m)
				return cmd
			}
		}
		return nil
	}
	a := groupWithSenders(t)
	if pick(a, 2) != nil {
		t.Fatal("not for an anonymous admin")
	}
	late := pick(a, 1)() // a follow-up has no name above it, but it has the menu
	a.send(pick(a, 3)()) // deleted: looked up through the message he still has there
	if u := a.rec.last(t).(*tg.UsersGetUsersRequest).ID[0].(*tg.InputUserFromMessage); u.MsgID != 13 || a.m().cur != "u11" {
		t.Fatalf("deleted message: %+v cur=%q", u, a.m().cur)
	}
	a.send(late)
	if a.m().cur != "u11" {
		t.Fatal("a late answer must not switch chats")
	}

	b := groupWithSenders(t)
	b.rec.err = tgerr.New(400, "MSG_ID_INVALID")
	b.send(pick(b, 1)())
	if m := b.m(); m.cur != "c9" || m.note != "" || !strings.Contains(ansi.Strip(m.View()), "mở chat lỗi") {
		t.Fatalf("an error stays in the group and is shown: cur=%q err=%q", m.cur, m.err)
	}
	b.rec.err, b.rec.users = nil, []tg.UserClass{&tg.UserEmpty{ID: 12}}
	b.send(pick(b, 1)())
	if m := b.m(); m.cur != "c9" || m.err == "" {
		t.Fatal("an unknown person is an error, not an empty chat")
	}
}
