package main

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

// The server reads reactions in batches and answers offset > 0 while some are left: ask again until it is 0,
// or the badge comes back on the next start.
func TestReadReactionsUntilDone(t *testing.T) {
	rec := &recorder{offsets: []int{120, 20, 0}}
	if err := readReactions(context.Background(), tg.NewClient(rec), &tg.InputPeerUser{UserID: 1}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range rec.calls {
		if _, ok := c.(*tg.MessagesReadReactionsRequest); ok {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("messages.readReactions sent %d times, want 3", n)
	}
}

// A reaction to an own message is announced like a new message, once: later updates about the same message
// repeat it while it is unseen. Not in muted chats, and not in the chat that is open in a focused window.
func TestReactionAnnounced(t *testing.T) {
	var mm tea.Model = newTestModel(t)
	send := func(msg tea.Msg) { mm, _ = mm.Update(msg) }
	toast := func() string { return mm.(model).toast }
	send(tea.WindowSizeMsg{Width: 120, Height: 30})
	send(chatsMsg{chats: []chat{
		{key: "u1", title: "Đạt", peer: &tg.InputPeerUser{UserID: 1}},
		{key: "c2", title: "Nhóm", peer: &tg.InputPeerChat{ChatID: 2}},
		{key: "c3", title: "Ồn ào", muted: true, peer: &tg.InputPeerChat{ChatID: 3}},
		{key: "u4", title: "Huy", peer: &tg.InputPeerUser{UserID: 4}},
	}})
	send(tea.KeyMsg{Type: tea.KeyCtrlN}) // open Đạt
	send(histMsg{mk: "c2", key: "c2", lines: []line{
		{id: 4, from: "Lan", sender: "u7", text: "ai đi ăn"},
		{id: 5, out: true, from: "Bạn", text: "hẹn  họp\nthứ hai"},
	}})

	send(reactMsg{key: "c2", id: 5, news: []newReact{{"u7", "?", "❤"}}})
	if got := toast(); got != "Nhóm · Lan thả ❤ vào: hẹn họp thứ hai" {
		t.Fatalf("toast = %q", got)
	}
	send(toastOff{mm.(model).toastSeq})
	send(reactMsg{key: "c2", id: 5, news: []newReact{{"u7", "Lan", "❤"}}}) // the same one again
	if got := toast(); got != "" {
		t.Fatalf("an announced reaction must not be announced again: %q", got)
	}
	send(reactMsg{key: "c2", id: 99, news: []newReact{{"u8", "Huy", "👍"}, {"u9", "Mai", "🔥"}}}) // not loaded
	if got := toast(); got != "Nhóm · Huy và 1 người khác thả 👍 vào: tin của bạn" {
		t.Fatalf("toast = %q", got)
	}
	send(toastOff{mm.(model).toastSeq})
	send(reactMsg{key: "u4", id: 1, news: []newReact{{"u4", "Huy", "👍"}}}) // a private chat: its name once
	if got := toast(); got != "Huy thả 👍 vào: tin của bạn" {
		t.Fatalf("toast = %q", got)
	}
	send(toastOff{mm.(model).toastSeq})
	send(reactMsg{key: "c3", id: 1, news: []newReact{{"u8", "Huy", "👍"}}})
	send(reactMsg{key: "u1", id: 1, news: []newReact{{"u1", "Đạt", "👍"}}}) // the open chat: seen at once
	if got := toast(); got != "" {
		t.Fatalf("muted or open chats are not announced: %q", got)
	}
	if mm.(model).chats[mm.(model).index("c2")].reacts == 0 {
		t.Fatal("announced reactions stay unread until the chat is opened")
	}
}

// A message in a group says who wrote it in the notice (title = the group, text = "Lan: …"); a private chat
// or a channel post does not need it.
func TestNewMessageNoticeSaysSender(t *testing.T) {
	var mm tea.Model = newTestModel(t)
	send := func(msg tea.Msg) { mm, _ = mm.Update(msg) }
	send(tea.WindowSizeMsg{Width: 120, Height: 30})
	send(chatsMsg{chats: []chat{
		{key: "u1", title: "Đạt", peer: &tg.InputPeerUser{UserID: 1}},
		{key: "c2", title: "Nhóm", peer: &tg.InputPeerChat{ChatID: 2}},
		{key: "c3", title: "Tin tức", broadcast: true, peer: &tg.InputPeerChannel{ChannelID: 3}},
	}})
	for _, c := range []struct{ key, from, want string }{
		{"c2", "Lan", "Nhóm · Lan: alo"},
		{"u1", "Đạt", "Đạt: alo"},
		{"c3", "Tin tức", "Tin tức: alo"},
	} {
		send(newMsg{key: c.key, line: line{id: 10, from: c.from, sender: "u7", text: "alo", at: time.Now()}})
		if got := mm.(model).toast; got != c.want {
			t.Errorf("%s: notice = %q, want %q", c.key, got, c.want)
		}
	}
}
