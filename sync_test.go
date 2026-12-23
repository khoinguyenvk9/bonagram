package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

// runNow runs the commands that answer at once and feeds the answers back; the ones that wait (a toast's end, a
// pause, the event queue) are left behind.
func (a *actionModel) runNow(c tea.Cmd) {
	if c == nil {
		return
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- c() }()
	select {
	case msg := <-got:
		switch msg := msg.(type) {
		case nil:
		case tea.BatchMsg:
			for _, sub := range msg {
				a.runNow(sub)
			}
		default:
			a.runNow(a.send(msg))
		}
	case <-time.After(150 * time.Millisecond):
	}
}

// asked returns the requests of type T made so far.
func asked[T any](r *recorder) []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []T
	for _, c := range r.calls {
		if v, ok := c.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

// groupModel is newActionModel plus a muted group "Nhóm ồn" (g7) that is not open.
func groupModel(t *testing.T) *actionModel {
	t.Helper()
	a := newActionModel(t)
	m := a.m()
	m.chats = append(m.chats, chat{key: "g7", title: "Nhóm ồn", muted: true, peer: &tg.InputPeerChat{ChatID: 7}})
	a.set(m)
	return a
}

func groupLine(id int, text string, mentioned bool) line {
	return line{id: id, from: "Hà", sender: "u12", text: text, at: time.Now(), mentioned: mentioned}
}

// A muted group stays quiet, except when somebody writes to you there.
func TestMutedGroupStillTellsAboutMentions(t *testing.T) {
	a := groupModel(t)
	a.send(newMsg{key: "g7", line: groupLine(20, "tán gẫu", false)})
	if a.m().toast != "" {
		t.Fatalf("a muted group made a notice: %q", a.m().toast)
	}
	a.send(newMsg{key: "g7", line: groupLine(21, "@bạn xem gấp", true)})
	if !strings.Contains(a.m().toast, "xem gấp") {
		t.Fatalf("a mention in a muted group must be told: %q", a.m().toast)
	}
	if r := listRow(t, a.m(), "Nhóm ồn"); !strings.Contains(r, " @ ") {
		t.Fatalf("the list does not show the mention: %q", r)
	}
	if got := a.m().windowTitle(); got != "(1) bonagram" {
		t.Fatalf("the tab title counts the mention of a muted chat, not its other messages: %q", got)
	}
	frameOK(t, *a.m())

	// opening the chat reads the mention, here and on the phone
	a.runNow(a.m2(func(m *model) tea.Cmd { return m.open(m.index("g7")) }))
	if r := listRow(t, a.m(), "Nhóm ồn"); strings.Contains(r, " @ ") {
		t.Fatalf("still marked after opening: %q", r)
	}
	if n := len(asked[*tg.MessagesReadMentionsRequest](a.rec)); n != 1 {
		t.Fatalf("messages.readMentions sent %d times, want 1", n)
	}
}

// m2 runs f on the model and keeps what it changed.
func (a *actionModel) m2(f func(*model) tea.Cmd) tea.Cmd {
	m := a.m()
	c := f(m)
	a.set(m)
	return c
}

// A message Telegram has not taken yet must not look sent.
func TestPendingMessageIsNotTicked(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(histMsg{mk: "u1", key: "u1", lines: nil})
	a.m2(func(m *model) tea.Cmd { m.in.SetValue("chào"); return nil })
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	if v := ansi.Strip(a.mm.View()); strings.Contains(v, "✓") || strings.Count(v, "◷") != 2 {
		t.Fatalf("pending: a clock in the list and in the chat, no tick:\n%s", v)
	}
	a.send(sentMsg{mk: "u1", text: "chào", id: 40})
	if v := ansi.Strip(a.mm.View()); strings.Contains(v, "◷") || strings.Count(v, "✓") != 2 {
		t.Fatalf("accepted: one tick in the list and in the chat:\n%s", v)
	}
	frameOK(t, *a.m())

	// one that failed while the box was in use stays, without any mark of being sent
	a.m2(func(m *model) tea.Cmd { m.in.SetValue("hỏng"); return nil })
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	a.m2(func(m *model) tea.Cmd { m.in.SetValue("đang viết"); return nil })
	a.send(sentMsg{mk: "u1", text: "hỏng", err: errStalled})
	v := ansi.Strip(a.mm.View())
	i := strings.Index(v, "chưa gửi được")
	if i < 0 {
		t.Fatalf("the failed message is not marked:\n%s", v)
	}
	if row := v[strings.LastIndex(v[:i], "\n")+1 : i]; strings.ContainsAny(row, "✓◷") {
		t.Fatalf("a failed message looks sent: %q", row)
	}
	if r := listRow(t, a.m(), "Đạt"); strings.ContainsAny(r, "✓◷") || !strings.Contains(r, "Chưa gửi được") {
		t.Fatalf("the list says it was sent: %q", r)
	}
}

func (a *actionModel) titles() string {
	var out []string
	for _, c := range a.m().chats {
		out = append(out, c.title)
	}
	return strings.Join(out, ",")
}

// archiveModel is groupModel with two archived chats: "Cũ" (c8) with notifications on, "Rác" (c9) muted.
func archiveModel(t *testing.T) *actionModel {
	t.Helper()
	a := groupModel(t)
	m := a.m()
	m.archived = map[string]chat{
		"c8": {key: "c8", title: "Cũ", date: 100, peer: &tg.InputPeerChannel{ChannelID: 8, AccessHash: 88}},
		"c9": {key: "c9", title: "Rác", date: 90, muted: true, peer: &tg.InputPeerChannel{ChannelID: 9}},
	}
	a.set(m)
	return a
}

func TestArchivedChatComesBackWithANewMessage(t *testing.T) {
	a := archiveModel(t)
	a.send(newMsg{key: "c9", line: groupLine(30, "quảng cáo", false)})
	if a.m().toast != "" || strings.Contains(a.titles(), "Rác") {
		t.Fatalf("a muted archived chat stays hidden and quiet: %q %q", a.m().toast, a.titles())
	}
	a.send(newMsg{key: "c8", line: groupLine(31, "còn đó không", false)})
	if !strings.HasPrefix(a.titles(), "Cũ,") || !strings.Contains(a.m().toast, "còn đó không") {
		t.Fatalf("an archived chat with notifications on comes back to the list: %q %q", a.m().toast, a.titles())
	}
	if c := a.m().chats[0]; c.unread != 1 || c.peer.(*tg.InputPeerChannel).AccessHash != 88 {
		t.Fatalf("it is the archived chat itself, with its peer: %+v", c)
	}
	a.send(newMsg{key: "c9", line: groupLine(32, "@bạn", true)})
	if !strings.HasPrefix(a.titles(), "Rác,") {
		t.Fatalf("a mention that is told must be findable in the list: %q", a.titles())
	}

	// the list is read again while the server still has them archived: they stay
	m := a.m()
	a.send(chatsMsg{chats: []chat{m.chats[m.index("u1")]}, archived: map[string]chat{"c8": {key: "c8"}, "c9": {key: "c9"}}})
	if got := a.titles(); !strings.Contains(got, "Cũ") || !strings.Contains(got, "Rác") {
		t.Fatalf("a reload hid them again: %q", got)
	}
	if strings.Contains(a.titles(), "Lan") {
		t.Fatalf("a chat that is gone on the server stayed: %q", a.titles())
	}
}

// What the phone does with the Archive is followed.
func TestArchiveChangedOnAnotherDevice(t *testing.T) {
	a := archiveModel(t)
	a.send(folderMoveMsg{"c8": mainFolder, "u3": archiveFolder})
	if got := a.titles(); strings.Contains(got, "Lan") || !strings.Contains(got, "Cũ") {
		t.Fatalf("list %q", got)
	}
	if _, ok := a.m().archived["u3"]; !ok || len(a.m().archived) != 2 {
		t.Fatalf("archived %v", a.m().archived)
	}
	a.send(folderMoveMsg{"u1": archiveFolder}) // the open chat is not taken away from under the user
	if a.m().curChat() == nil {
		t.Fatal("the open chat vanished")
	}
	frameOK(t, *a.m())
}

func TestSearchFindsArchivedChats(t *testing.T) {
	a := archiveModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyCtrlK})
	a.typeText("cu") // no accents, too short for the server
	vis := a.m().visible()
	if len(vis) != 1 || a.m().chatAt(vis[0]).key != "c8" {
		t.Fatalf("found %v", vis)
	}
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	if a.m().cur != "c8" {
		t.Fatalf("open chat %q", a.m().cur)
	}
	m := a.m()
	a.send(chatsMsg{chats: []chat{m.chats[m.index("u1")]}, archived: map[string]chat{"c8": {key: "c8"}}})
	if a.m().curChat() == nil {
		t.Fatal("a reload took the open chat away")
	}
}

// After a long sleep Telegram may refuse to replay what was missed: the app must not show a hole as if it was all.
func TestGapReloadsWhatMayMissMessages(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.m2(func(m *model) tea.Cmd {
		m.msgs["c7"], m.msgs["c7#3"], m.msgs["u3"] = []line{{id: 1}}, []line{{id: 2}}, []line{{id: 3}}
		return nil
	})
	a.send(gapMsg{key: "c7"})
	if _, ok := a.m().msgs["c7"]; ok {
		t.Fatal("the chat with the hole is still cached")
	}
	if _, ok := a.m().msgs["c7#3"]; ok {
		t.Fatal("its topics are still cached")
	}
	if _, ok := a.m().msgs["u3"]; !ok {
		t.Fatal("another chat was dropped for nothing")
	}
	if !a.m().resync {
		t.Fatal("the list (unread counts, last messages) must be read again")
	}

	// a hole anywhere (private chats): the open one is read again at once, when the user is at its end
	a.rec.msgs = []tg.MessageClass{&tg.Message{ID: 9, Message: "tin bị lỡ", PeerID: &tg.PeerUser{UserID: 1}, Date: int(time.Now().Unix())}}
	a.runNow(a.send(gapMsg{}))
	if _, ok := a.m().msgs["u3"]; ok {
		t.Fatal("u3 is still cached")
	}
	if ls := a.m().lines(); len(ls) == 0 || ls[len(ls)-1].text != "tin bị lỡ" {
		t.Fatalf("the open chat was not read again: %+v", ls)
	}
}

func TestGapDoesNotMoveAReader(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	var ls []line
	for i := 1; i <= 80; i++ {
		ls = append(ls, line{id: i, from: "Đạt", sender: "u1", text: "tin", at: time.Now()})
	}
	a.send(histMsg{mk: "u1", key: "u1", lines: ls})
	a.send(tea.KeyMsg{Type: tea.KeyPgUp})
	at := a.m().vp.YOffset
	a.runNow(a.send(gapMsg{}))
	if m := a.m(); m.vp.YOffset != at || len(m.lines()) != 80 || !m.detached["u1"] {
		t.Fatalf("offset %d (was %d), %d lines, detached %v", m.vp.YOffset, at, len(m.lines()), m.detached["u1"])
	}
	frameOK(t, *a.m())
}

func TestReloadReadsTheOpenChat(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	m := a.m()
	c := m.chats[m.index("u1")]
	c.unread = 3
	a.send(chatsMsg{chats: []chat{c}})
	if n := a.m().curChat().unread; n != 3 {
		t.Fatalf("only glanced at (Ctrl+N): it stays unread, got %d", n)
	}
	a.m2(func(m *model) tea.Cmd { m.lazy = ""; return nil })
	a.send(chatsMsg{chats: []chat{c}})
	if n := a.m().curChat().unread; n != 0 {
		t.Fatalf("the open chat is on screen, yet shows %d unread", n)
	}
}

func TestLostConnectionIsShown(t *testing.T) {
	a := newActionModel(t)
	a.m2(func(m *model) tea.Cmd { m.conn = &connState{}; return nil })
	const says = "Mất kết nối"
	a.m().conn.set(false, time.Now())
	if strings.Contains(a.mm.View(), says) {
		t.Fatal("a blip of a moment is not worth a warning")
	}
	a.m().conn.set(false, time.Now().Add(time.Hour)) // still down: counts from the first loss
	a.m().conn.lost.Store(time.Now().Add(-connGrace).UnixNano())
	if !strings.Contains(a.mm.View(), says) {
		t.Fatalf("no warning:\n%s", ansi.Strip(a.mm.View()))
	}
	frameOK(t, *a.m())
	a.m().conn.set(true, time.Now())
	if strings.Contains(a.mm.View(), says) {
		t.Fatal("the connection is back")
	}
}

func TestMuteAndPinsFollowThePhone(t *testing.T) {
	a := groupModel(t)
	now := int(time.Now().Unix())
	a.send(muteMsg{key: "g7", until: 0})
	a.send(newMsg{key: "g7", line: groupLine(40, "nghe chưa", false)})
	if !strings.Contains(a.m().toast, "nghe chưa") {
		t.Fatal("unmuted on the phone: it must tell again")
	}
	a.m2(func(m *model) tea.Cmd { m.toast = ""; return nil })
	a.send(muteMsg{key: "g7", until: now + 3600})
	a.send(newMsg{key: "g7", line: groupLine(41, "im nào", false)})
	if a.m().toast != "" {
		t.Fatal("muted for an hour on the phone")
	}
	late := groupLine(42, "hết giờ", false)
	late.at = time.Now().Add(2 * time.Hour)
	a.send(newMsg{key: "g7", line: late})
	if !strings.Contains(a.m().toast, "hết giờ") {
		t.Fatal("the hour is over: it must tell again")
	}

	a.send(pinMoveMsg{key: "u3", pinned: true})
	if !strings.HasPrefix(a.titles(), "Lan,") {
		t.Fatalf("pinned: %q", a.titles())
	}
	a.send(pinOrderMsg{order: []string{"u1", "g7"}}) // Lan is not pinned any more
	if !strings.HasPrefix(a.titles(), "Đạt,Nhóm ồn") {
		t.Fatalf("order: %q", a.titles())
	}
	for _, c := range a.m().chats {
		if c.pinned != (c.key != "u3") {
			t.Fatalf("%s pinned %v", c.title, c.pinned)
		}
	}
	a.send(pinOrderMsg{unknown: true})
	if !a.m().resync {
		t.Fatal("an order the update does not tell is read from the server")
	}
}

func TestLoadChatsKeepsTheArchive(t *testing.T) {
	soon := int(time.Now().Unix()) + 3600
	ch := func(id int64, title string) tg.ChatClass {
		return &tg.Channel{ID: id, Title: title, AccessHash: id * 11}
	}
	d := func(id int64, folder, mute int) tg.DialogClass {
		return &tg.Dialog{Peer: &tg.PeerChannel{ChannelID: id}, FolderID: folder, Pinned: true, Pts: 5, UnreadMentionsCount: 2, NotifySettings: tg.PeerNotifySettings{MuteUntil: mute}}
	}
	rec := &recorder{dialogs: &tg.MessagesDialogs{
		Dialogs: []tg.DialogClass{d(1, mainFolder, 0), d(2, archiveFolder, 0), d(3, archiveFolder, soon)},
		Chats:   []tg.ChatClass{ch(1, "Chính"), ch(2, "Cũ"), ch(3, "Rác")},
	}}
	cs, ar, tracks, err := loadChats(t.Context(), tg.NewClient(rec), false)
	if err != nil || len(cs) != 1 || cs[0].title != "Chính" || cs[0].mentions != 2 {
		t.Fatalf("list %+v, err %v", cs, err)
	}
	if a := ar["c2"]; a.title != "Cũ" || a.muted || a.pinned || a.peer == nil {
		t.Fatalf("archived %+v", a)
	}
	if a := ar["c3"]; !a.muted || a.muteTill != soon {
		t.Fatalf("archived and muted %+v", a)
	}
	var ids []int64
	for _, x := range tracks {
		ids = append(ids, x.id)
	}
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("followed channels %v: the list and the archived ones that may tell something", ids)
	}
}

// A message that is on its way, or could not be sent, exists only here: reading a chat again must not lose it.
func TestReloadsKeepWhatWasNotSent(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	wait := line{from: "Bạn", text: "đang chờ mạng", out: true, at: time.Now()}
	bad := line{from: "Bạn", text: "gửi lỗi", out: true, failed: true, at: time.Now()}
	a.m2(func(m *model) tea.Cmd {
		m.msgs["u1"] = append(m.msgs["u1"], wait)
		m.msgs["u3"] = []line{{id: 3, from: "Lan", text: "cũ"}, bad}
		return nil
	})
	has := func(mk, text string) bool {
		n := 0
		for _, l := range a.m().msgs[mk] {
			if l.text == text {
				n++
			}
		}
		return n == 1
	}
	fresh := []line{{id: 50, from: "Đạt", text: "mới", at: time.Now()}}
	a.send(gapMsg{})
	a.send(histMsg{mk: "u1", key: "u1", lines: fresh})
	if !has("u1", "đang chờ mạng") || !has("u1", "mới") {
		t.Fatalf("open chat: %+v", a.m().msgs["u1"])
	}
	a.send(sentMsg{mk: "u1", text: "đang chờ mạng", id: 51})
	if ls := a.m().msgs["u1"]; ls[len(ls)-1].id != 51 {
		t.Fatalf("its number was lost: %+v", ls)
	}

	before := a.rec.count()
	a.runNow(a.m2(func(m *model) tea.Cmd { return m.open(m.index("u3")) }))
	if a.rec.count() == before || has("u3", "cũ") {
		t.Fatalf("a chat with a hole is read again when opened: %+v", a.m().msgs["u3"])
	}
	if !has("u3", "gửi lỗi") {
		t.Fatalf("the failed message is gone, and its text with it: %+v", a.m().msgs["u3"])
	}

	// the same when an old stretch of the chat is left
	a.m2(func(m *model) tea.Cmd { m.detached["u3"] = true; return nil })
	a.m2(func(m *model) tea.Cmd { return m.open(m.index("u1")) })
	if !has("u3", "gửi lỗi") {
		t.Fatal("leaving an old stretch lost it")
	}
}
