package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

var (
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
	enter = tea.KeyMsg{Type: tea.KeyEnter}
)

// searchModel is archiveModel (Đạt open, Lan, a muted group, archived chats) whose server finds one message
// with the text given, in the chat of peer p.
func searchModel(t *testing.T, id int, p tg.PeerClass, text string) *actionModel {
	t.Helper()
	a := archiveModel(t)
	a.rec.users = []tg.UserClass{&tg.User{ID: 1, FirstName: "Đạt"}, &tg.User{ID: 3, FirstName: "Lan"}}
	a.rec.chats = []tg.ChatClass{&tg.Channel{ID: 8, Title: "Cũ", AccessHash: 1}, &tg.Channel{ID: 5, Title: "Diễn đàn", AccessHash: 1, Forum: true}}
	a.rec.msgs = []tg.MessageClass{&tg.Message{ID: id, PeerID: p, Message: text, Date: int(time.Now().Add(-48 * time.Hour).Unix())}}
	return a
}

// search types q into the chat search and waits for what the server finds.
func (a *actionModel) search(q string) {
	a.send(tea.KeyMsg{Type: tea.KeyCtrlK})
	a.runAll(a.key(q))
}

func TestSearchFindsMessagesInEveryChat(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerUser{UserID: 3}, "chào chị, hôm trước em hỏi, mật khẩu wifi là 12345678")
	m := a.m()
	m.chats[m.index("u3")].unread = 4
	a.set(m)
	a.search("mat khau")

	if got := asked[*tg.MessagesSearchGlobalRequest](a.rec); len(got) != 1 || got[0].Q != "mat khau" {
		t.Fatalf("one search over all chats: %+v", got)
	}
	v := plainView(a.m())
	if !strings.Contains(v, "Tin nhắn ─") || !strings.Contains(v, "mật khẩu") {
		t.Fatalf("the message is not listed under its own heading, with the match in view:\n%s", v)
	}
	if strings.Count(v, "Lan") != 1 {
		t.Fatalf("the result names its chat:\n%s", v)
	}
	frameOK(t, *a.m())

	before := len(asked[*tg.MessagesGetHistoryRequest](a.rec))
	a.runAll(a.send(enter))
	m = a.m()
	if m.cur != "u3" || !m.browse || m.lines()[m.bsel].id != 77 {
		t.Fatalf("Enter opens the chat at the message: %q %v", m.cur, m.browse)
	}
	h := asked[*tg.MessagesGetHistoryRequest](a.rec)[before:]
	if len(h) != 1 || h[0].OffsetID != 77 {
		t.Fatalf("only the messages around it are loaded (the newest page would replace them): %+v", h)
	}
	if n := len(asked[*tg.MessagesReadHistoryRequest](a.rec)); n != 0 || m.chats[m.index("u3")].unread != 4 {
		t.Fatalf("the unread messages are not on screen, so they stay unread (%d reads)", n)
	}
	if m.opening != "" {
		t.Fatal("still says it is loading")
	}

	a.runAll(a.send(esc)) // leaves selecting
	a.runAll(a.send(esc)) // back to the newest messages
	m = a.m()
	if m.detached[m.mk()] || m.chats[m.index("u3")].unread != 0 || len(asked[*tg.MessagesReadHistoryRequest](a.rec)) != 1 {
		t.Fatal("back at the end of the chat its messages are read")
	}
}

// A result in the open chat that is loaded already: no request, and the draft stays.
func TestSearchResultInTheOpenChat(t *testing.T) {
	a := searchModel(t, 5, &tg.PeerUser{UserID: 1}, "xin chào")
	a.send(esc)
	a.typeText("đang viết dở")
	a.search("xin chao")
	n := a.rec.count()
	a.runAll(a.send(enter))
	m := a.m()
	if m.cur != "u1" || !m.browse || m.lines()[m.bsel].id != 5 || a.rec.count() != n {
		t.Fatalf("goes straight to the loaded message: %q browse=%v, %d requests", m.cur, m.browse, a.rec.count()-n)
	}
	if m.in.Value() != "đang viết dở" || m.searching {
		t.Fatalf("draft %q searching=%v", m.in.Value(), m.searching)
	}
}

// An archived chat opened by one of its messages is the archived chat itself: its peer, its unread count.
func TestSearchResultInAnArchivedChat(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerChannel{ChannelID: 8}, "hợp đồng thuê nhà")
	m := a.m()
	c := m.archived["c8"]
	c.unread = 3
	m.archived["c8"] = c
	a.set(m)
	a.search("hop dong")
	a.runAll(a.send(enter))
	m = a.m()
	i := m.index("c8")
	if m.cur != "c8" || i < 0 {
		t.Fatalf("the chat is not open: %q", m.cur)
	}
	if got := m.chats[i]; got.unread != 3 || got.peer.(*tg.InputPeerChannel).AccessHash != 88 || !got.popped || strings.Contains(got.last, "hợp đồng") {
		t.Fatalf("not the archived chat itself: %+v", got)
	}
}

// A message in a forum opens its topic, not the one open last.
func TestSearchResultInAForumTopic(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerChannel{ChannelID: 5}, "lịch họp tuần")
	a.rec.msgs[0].(*tg.Message).SetReplyTo(&tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 20})
	a.rec.topics = []tg.ForumTopicClass{&tg.ForumTopic{ID: 10, Title: "Chung"}, &tg.ForumTopic{ID: 20, Title: "Họp"}}
	m := a.m()
	m.chats = append(m.chats, chat{key: "c5", title: "Diễn đàn", forum: true, topic: 10, topics: []topic{{id: 10, title: "Chung"}, {id: 20, title: "Họp"}},
		peer: &tg.InputPeerChannel{ChannelID: 5}})
	a.set(m)
	a.search("lich hop")
	a.runAll(a.send(enter))
	m = a.m()
	if c := m.curChat(); c == nil || c.key != "c5" || c.topic != 20 {
		t.Fatalf("wrong topic: %+v", c)
	}
	if got := asked[*tg.MessagesGetRepliesRequest](a.rec); len(got) != 1 || got[0].MsgID != 20 || got[0].OffsetID != 77 {
		t.Fatalf("the messages around it, in its topic: %+v", got)
	}
	if !m.browse || m.lines()[m.bsel].id != 77 {
		t.Fatal("the message is not highlighted")
	}
}

// In a group the row says who wrote, also when the match is far into the text; the name itself is not a match.
func TestSearchResultNamesTheSender(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerChannel{ChannelID: 8}, "chị ơi hôm trước em có gửi bản hợp đồng cho Lan rồi đó")
	a.rec.msgs[0].(*tg.Message).SetFromID(&tg.PeerUser{UserID: 3})
	a.search("lan")
	v := plainView(a.m())
	if !strings.Contains(v, "Lan: …cho Lan rồi") {
		t.Fatalf("sender and match:\n%s", v)
	}
}

// One of the two searches failing must not hide what the other found.
func TestOneFailedSearchKeepsTheOther(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerUser{UserID: 3}, "mật khẩu wifi")
	a.search("mat khau")
	m := a.m()
	people, hits := []chat{{key: "u50", title: "Mật Khẩu"}}, m.found
	a.send(peopleMsg{seq: m.fseq, err: errors.New("hỏng"), hits: hits})
	if v := plainView(a.m()); !strings.Contains(v, "mật khẩu wifi") || !strings.Contains(a.m().toast, "hỏng") {
		t.Fatalf("messages lost with the people: %q\n%s", a.m().toast, v)
	}
	a.send(peopleMsg{seq: m.fseq, found: people, hitsErr: errors.New("hỏng nữa")})
	if v := plainView(a.m()); !strings.Contains(v, "Mật Khẩu") || !strings.Contains(a.m().toast, "hỏng nữa") {
		t.Fatalf("people lost with the messages: %q\n%s", a.m().toast, v)
	}
}

// The forward popup picks a chat: messages are of no use there.
func TestForwardPopupDoesNotSearchMessages(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerUser{UserID: 3}, "mật khẩu wifi")
	a.key("f")
	a.runAll(a.key("mat khau"))
	if len(asked[*tg.ContactsSearchRequest](a.rec)) != 1 || len(asked[*tg.MessagesSearchGlobalRequest](a.rec)) != 0 {
		t.Fatal("the popup asks for people only")
	}
}

// While an old stretch is shown, a new message is not on screen: it is counted and told, not read.
func TestNewMessageWhileReadingAnOldStretch(t *testing.T) {
	a := searchModel(t, 77, &tg.PeerUser{UserID: 3}, "mật khẩu wifi")
	a.search("mat khau")
	a.runAll(a.send(enter))
	a.send(newMsg{key: "u3", line: line{id: 90, from: "Lan", sender: "u3", text: "em ơi", at: time.Now(), mentioned: true}})
	m := a.m()
	if m.chats[m.index("u3")].unread != 1 || !strings.Contains(m.toast, "em ơi") {
		t.Fatalf("unread=%d toast=%q", m.chats[m.index("u3")].unread, m.toast)
	}
	a.runNow(a.send(tea.FocusMsg{}))
	if n := len(asked[*tg.MessagesReadHistoryRequest](a.rec)); n != 0 {
		t.Fatalf("%d reads of messages nobody saw", n)
	}
	if n := len(asked[*tg.MessagesReadMentionsRequest](a.rec)); n != 0 || a.m().chats[a.m().index("u3")].mentions != 1 {
		t.Fatalf("the mention was taken for seen (%d requests)", n)
	}
}
