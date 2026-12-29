package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// An error stays in the title box until it is dismissed, but it must not hide what happens after it: a later
// notice shows over it while it lasts, a new error replaces a notice at once, and Esc puts the error away.
func TestErrorDoesNotHideLaterNotices(t *testing.T) {
	a := newActionModel(t)
	a.send(doneMsg{"tải ảnh lỗi: hỏng", true, nil})
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "tải ảnh lỗi: hỏng") {
		t.Fatal("the error is not shown")
	}
	a.send(doneMsg{"Đã lưu a.jpg", false, nil})
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "Đã lưu a.jpg") {
		t.Fatal("a notice after an error is hidden behind it")
	}
	a.send(toastOff{a.m().toastSeq})
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "tải ảnh lỗi: hỏng") {
		t.Fatal("the error should be back once the notice is over")
	}
	a.send(doneMsg{"Đã lưu b.jpg", false, nil})
	a.send(doneMsg{"lỗi mới", true, nil})
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "lỗi mới") {
		t.Fatal("a new error should show at once, not after the notice before it")
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	if m := a.m(); m.err != "" {
		t.Fatalf("Esc should put the error away, still %q", m.err)
	}
}

// A message too long for the box goes on in the row below instead of being cut in the middle: the end of an
// error is where it says why.
func TestLongNoticeIsNotCutInHalf(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.WindowSizeMsg{Width: 110, Height: 30})
	long := "tải ảnh lỗi: không nhận được dữ liệu trong 60 giây (create connection to DC 4: context deadline exceeded)"
	a.send(doneMsg{long, true, nil})
	v := ansi.Strip(a.m().View())
	if !strings.Contains(v, "tải ảnh lỗi") || !strings.Contains(v, "deadline exceeded)") {
		t.Fatalf("the whole error should be readable:\n%s", strings.Join(strings.Split(v, "\n")[:4], "\n"))
	}
	for i, row := range strings.Split(a.m().View(), "\n") {
		if w := ansi.StringWidth(row); w != 110 {
			t.Fatalf("row %d is %d cells wide", i, w)
		}
	}
}

func TestErrorsAreSaidInVietnamese(t *testing.T) {
	for want, err := range map[string]error{
		"Telegram bắt chờ 30 giây": tgerr.New(420, "FLOOD_WAIT_30"),
		"Telegram không trả lời":   fmt.Errorf("no response in 30s: %w", context.DeadlineExceeded),
		"CHAT_WRITE_FORBIDDEN":     tgerr.New(403, "CHAT_WRITE_FORBIDDEN"),
		"tệp hỏng":                 fmt.Errorf("tệp hỏng"),
	} {
		if got := errText(err); !strings.Contains(got, want) {
			t.Errorf("errText(%v) = %q, want %q", err, got, want)
		}
	}
}

// A message Telegram did not take must not sit in the chat looking sent while its text is gone from the box.
func TestFailedSendGivesTheTextBack(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	typeIn := func(s string) { a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	pending := func(text string) *line {
		for _, l := range a.m().lines() {
			if l.out && l.id == 0 && l.text == text {
				return &l
			}
		}
		return nil
	}
	mk := a.m().mk()

	typeIn("**đậm** nhé")
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	if pending("đậm nhé") == nil || a.m().in.Value() != "" {
		t.Fatal("setup: the message should be shown as sent, the box empty")
	}
	a.send(sentMsg{mk: mk, text: "đậm nhé", err: fmt.Errorf("x")})
	if m := a.m(); m.in.Value() != "**đậm** nhé" || pending("đậm nhé") != nil || !strings.Contains(m.err, "gửi lỗi") {
		t.Fatalf("the text should be back in the box as typed: box %q, still listed %v, err %q", m.in.Value(), pending("đậm nhé") != nil, m.err)
	}

	a.send(tea.KeyMsg{Type: tea.KeyEnter}) // tries again
	typeIn("viết tiếp")                    // and the user goes on writing
	a.send(sentMsg{mk: mk, text: "đậm nhé", err: fmt.Errorf("x")})
	l := pending("đậm nhé")
	if m := a.m(); m.in.Value() != "viết tiếp" || l == nil || !l.failed || !strings.Contains(ansi.Strip(m.View()), "chưa gửi được") {
		t.Fatalf("what is being written stays; the failed message is marked: box %q, line %+v", m.in.Value(), l)
	}
}

// Requests that only read get a deadline (gotd then reconnects, asks once more, and fails): without one a
// lost answer left the chat empty, the search spinning and older messages unloadable for good. Requests
// that change something must not be sent twice, and downloads have their own watchdog.
func TestReadRequestsHaveADeadline(t *testing.T) {
	for _, in := range []interface{ TypeName() string }{
		&tg.MessagesGetHistoryRequest{}, &tg.MessagesGetDialogsRequest{}, &tg.MessagesSearchRequest{},
		&tg.ContactsSearchRequest{}, &tg.ChannelsGetParticipantsRequest{}, &tg.UsersGetUsersRequest{},
	} {
		if replyWithin(in.(interface{ Encode(*bin.Buffer) error })) != replyWait {
			t.Errorf("%s should have a deadline", in.TypeName())
		}
	}
	for _, in := range []interface{ TypeName() string }{
		&tg.MessagesSendMessageRequest{}, &tg.MessagesForwardMessagesRequest{}, &tg.MessagesDeleteMessagesRequest{},
		&tg.UploadGetFileRequest{}, &tg.UpdatesGetDifferenceRequest{}, &tg.MessagesReadHistoryRequest{},
	} {
		if replyWithin(in.(interface{ Encode(*bin.Buffer) error })) != 0 {
			t.Errorf("%s must not be given a deadline", in.TypeName())
		}
	}
}

// A chat being opened says so; one that could not be loaded says that, instead of an empty pane either way.
func TestOpeningChatSaysWhatIsHappening(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN}) // opens u3: its messages are on their way
	if v := ansi.Strip(a.m().View()); a.m().cur != "u3" || !strings.Contains(v, "Đang tải tin nhắn") {
		t.Fatalf("an opening chat (%s) should say it is loading", a.m().cur)
	}
	a.send(histMsg{mk: "u3", key: "u3", err: fmt.Errorf("x")})
	if v := ansi.Strip(a.m().View()); strings.Contains(v, "Đang tải tin nhắn") || !strings.Contains(v, "Không tải được tin nhắn") {
		t.Fatal("a failed load should say so")
	}
	a.send(histMsg{mk: "u3", key: "u3"})
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "Chưa có tin nhắn") {
		t.Fatal("an empty chat should say it is empty")
	}
}

// The send and attach buttons act when the mouse button is let go over them, not when it goes down: a press
// in the wrong place can be taken back by moving away.
func TestButtonsActOnRelease(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("gửi nhé")})
	m := a.m()
	x := m.side + 1 + 3 + max(m.vp.Width-6, 4) - 2 // inside the send button, the last one of the row
	ev := func(x int, act tea.MouseAction) tea.MouseMsg {
		return tea.MouseMsg{X: x, Y: m.h - 3, Button: tea.MouseButtonLeft, Action: act}
	}
	if cmd := a.send(ev(x, tea.MouseActionPress)); cmd != nil || a.m().in.Value() != "gửi nhé" {
		t.Fatal("a press alone sent the message")
	}
	if cmd := a.send(ev(m.side+5, tea.MouseActionRelease)); cmd != nil || a.m().in.Value() != "gửi nhé" {
		t.Fatal("letting go somewhere else should send nothing")
	}
	a.send(ev(x, tea.MouseActionPress)) // armed, then the guide opens and takes the release
	a.send(tea.KeyMsg{Type: tea.KeyF1})
	a.send(ev(x, tea.MouseActionRelease))
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd := a.send(ev(x, tea.MouseActionRelease)); cmd != nil || a.m().in.Value() != "gửi nhé" {
		t.Fatal("a release long after the press, with a popup in between, sent the message")
	}
	a.send(ev(x, tea.MouseActionPress))
	if cmd := a.send(ev(x, tea.MouseActionRelease)); cmd == nil || a.m().in.Value() != "" {
		t.Fatal("a click on the button should send")
	}
}

// Esc, once nothing is left to cancel, puts the open chat away like Telegram does: the pane asks to choose a
// chat again, so nobody reads the messages over the user's shoulder. The draft is kept.
func TestEscClosesTheChat(t *testing.T) {
	a := newActionModel(t) // browsing, in chat u1
	esc := func() { a.send(tea.KeyMsg{Type: tea.KeyEsc}) }
	esc()
	if m := a.m(); m.browse || m.cur != "u1" {
		t.Fatal("the first Esc only leaves browsing")
	}
	a.send(tea.KeyMsg{Type: tea.KeyCtrlR}) // reply to the newest message
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("nháp")})
	esc()
	if m := a.m(); m.reply != nil || m.cur != "u1" {
		t.Fatal("Esc with a reply open only drops the reply")
	}
	a.send(doneMsg{"lỗi gì đó", true, nil})
	esc()
	if m := a.m(); m.err != "" || m.cur != "u1" {
		t.Fatal("Esc with an error showing only puts the error away")
	}
	esc()
	m := a.m()
	if v := ansi.Strip(m.View()); m.cur != "" || !strings.Contains(v, "Chọn một chat") || strings.Contains(v, "xin chào") {
		t.Fatalf("the chat should be closed and its messages gone from the screen (cur %q)", m.cur)
	}
	if !m.searching || m.in.Value() != "" {
		t.Fatalf("with no chat open the keys go to the chat search: searching %v, box %q", m.searching, m.in.Value())
	}
	frameOK(t, *m)
	esc() // nothing open: nothing happens
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	if m := a.m(); m.cur != "u1" || m.in.Value() != "nháp" || !strings.Contains(ansi.Strip(m.View()), "xin chào") {
		t.Fatalf("opening the chat again brings back its messages and the draft: cur %q box %q", m.cur, m.in.Value())
	}
}

// A reply that could not be sent comes back as a reply to the same message.
func TestFailedReplyKeepsItsTarget(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlR}) // replies to message 6
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("được")})
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	if a.m().reply != nil {
		t.Fatal("setup: sending ends the reply")
	}
	a.send(sentMsg{mk: a.m().mk(), text: "được", err: fmt.Errorf("x")})
	if m := a.m(); m.in.Value() != "được" || m.reply == nil || m.reply.id != 6 {
		t.Fatalf("box %q, reply %+v", m.in.Value(), m.reply)
	}
}

// The photo of an old message has an expired file reference: the message is read again and the photo fetched
// with the new one, as files already were.
func TestOldPhotoGetsAFreshReference(t *testing.T) {
	home := homeIn(t)
	photo := func(ref byte) *tg.Message {
		return &tg.Message{ID: 9, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: 77, FileReference: []byte{ref}, Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{Type: "y", W: 10, H: 10}}}}}
	}
	a := newActionModel(t)
	a.rec.file = []byte("jpeg-bytes")
	fresh := photo(2)
	fresh.FromID, fresh.PeerID = &tg.PeerUser{UserID: 1}, &tg.PeerUser{UserID: 1}
	a.rec.msgs = []tg.MessageClass{fresh}
	a.rec.users = []tg.UserClass{&tg.User{ID: 1, FirstName: "Đạt"}}
	a.rec.fileErrs = []error{tgerr.New(400, "FILE_REFERENCE_EXPIRED")}
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 9, from: "Đạt", sender: "u1", text: "[ảnh]", at: time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local), msg: photo(1)}}})
	m := a.m()
	a.run(m.savePhotoCmd(m.lines()[0]))
	a.set(m)
	if b, err := os.ReadFile(filepath.Join(home, "Downloads", "photo-2026-01-02-030405.jpg")); err != nil || string(b) != "jpeg-bytes" {
		t.Fatalf("the photo should have been fetched with the new reference: %v %q (err %q)", err, b, a.m().err)
	}
	var refs []byte
	for _, c := range a.rec.calls {
		if g, ok := c.(*tg.UploadGetFileRequest); ok {
			refs = append(refs, g.Location.(*tg.InputPhotoFileLocation).FileReference...)
		}
	}
	if len(refs) < 2 || refs[0] != 1 || refs[len(refs)-1] != 2 {
		t.Fatalf("file references asked with: %v", refs)
	}
}

// A chat only glanced at with Ctrl+N and put away with Esc before the read delay stays unread: the delayed
// mark must not fire for a chat that is no longer open.
func TestGlancedChatClosedWithEscStaysUnread(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})   // leaves browsing
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN}) // glances at u3
	m := a.m()
	if m.cur != "u3" || m.lazy != "u3" {
		t.Fatalf("setup: cur %q lazy %q", m.cur, m.lazy)
	}
	mk, seq, n := m.mk(), m.lazySeq, a.rec.count()
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // nothing to cancel: closes it
	if a.m().cur != "" {
		t.Fatal("setup: Esc should have closed the chat")
	}
	a.run(a.send(readLater{mk, seq}))
	if a.rec.count() != n {
		t.Fatalf("a closed chat was marked read: %T", a.rec.last(t))
	}
}

// Closing the chat with Esc must leave nothing of it behind: a drag over the empty pane once drew its rows
// again (and copied them), its links stayed hoverable and clickable, and a picture still loading opened.
func TestClosedChatLeavesNothingBehind(t *testing.T) {
	a := newActionModel(t)
	secret := &tg.Message{ID: 1, Message: "bí mật https://example.com", Entities: []tg.MessageEntityClass{&tg.MessageEntityURL{Offset: 7, Length: 19}}}
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 1, from: "Đạt", sender: "u1", text: secret.Message, at: time.Now(), msg: secret}}})
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leaves browsing
	m := a.m()
	if len(m.links) == 0 || len(m.rows) == 0 {
		t.Fatalf("setup: links %d rows %d", len(m.links), len(m.rows))
	}
	m.hover = m.links[0].url
	a.set(m)
	x, y := m.side+1+gutter, m.msgY()
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // closes the chat
	m = a.m()
	if m.cur != "" || m.hover != "" || len(m.links) != 0 || len(m.rows) != 0 {
		t.Fatalf("closed chat kept: cur %q hover %q links %d rows %d", m.cur, m.hover, len(m.links), len(m.rows))
	}
	old := clipboard
	clipboard = func(s string) { t.Errorf("copied from a closed chat: %q", s) }
	defer func() { clipboard = old }()
	for dy := 0; dy < m.vp.Height; dy++ { // drag over every row of the empty pane
		a.send(tea.MouseMsg{X: x, Y: y + dy, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		a.send(tea.MouseMsg{X: x + 9, Y: y + dy, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
		if v := ansi.Strip(a.m().View()); strings.Contains(v, "bí mật") {
			t.Fatalf("a drag at row %d drew the closed chat again", dy)
		}
		a.run(a.send(tea.MouseMsg{X: x + 9, Y: y + dy, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease}))
	}

	a.send(viewMsg{v: viewer{title: "ảnh của chat đã đóng"}}) // a download that ends after the chat was closed
	if a.m().viewer != nil {
		t.Fatal("a picture of the closed chat opened")
	}
	if cmd := a.send(playMsg{path: "/tmp/x.mp4"}); cmd != nil {
		t.Fatal("a video of the closed chat played")
	}
}

// A file name is remote text: it reaches notices and paths, so it carries no control characters.
func TestDocNameHasNoControlCharacters(t *testing.T) {
	d := &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "a\x1b]0;x\x07\nb.pdf"}}}
	if n := docName(d); strings.ContainsAny(n, "\x1b\x07\n") || !strings.HasSuffix(n, "b.pdf") {
		t.Fatalf("docName = %q", n)
	}
}

// Findings of the review of this change, each seen failing first.

// A message that fails while the user has begun a reply to something else must not come back under that
// reply (Enter would have sent it as an answer to the wrong message): it stays in the list, marked.
func TestFailedSendDoesNotJoinAnotherReply(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("không phải trả lời")})
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlR}) // meanwhile: a reply to message 6, nothing typed yet
	if a.m().reply == nil {
		t.Fatal("setup: a reply should be open")
	}
	a.send(sentMsg{mk: a.m().mk(), text: "không phải trả lời", err: fmt.Errorf("x")})
	m := a.m()
	if m.in.Value() != "" {
		t.Fatalf("the failed text went into the box under another reply: %q", m.in.Value())
	}
	if ls := m.lines(); !ls[len(ls)-1].failed {
		t.Fatal("the failed message should stay, marked")
	}
}

// Mentions of people without a username travel as entities picked from the suggestions (m.pend): a failed
// send gives them back with the text, or the retry would send "@Name" as plain words.
func TestFailedSendKeepsItsMentions(t *testing.T) {
	a := newActionModel(t)
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	m := a.m()
	m.in.SetValue("@Lan Anh xem nhé")
	m.pend = []member{{id: 9, hash: 1, name: "Lan Anh"}}
	a.set(m)
	msg := a.send(tea.KeyMsg{Type: tea.KeyEnter})().(sentMsg)
	if a.m().pend != nil {
		t.Fatal("setup: sending uses the picked mentions up")
	}
	msg.err = fmt.Errorf("x")
	a.send(msg)
	if m := a.m(); m.in.Value() != "@Lan Anh xem nhé" || len(m.pend) != 1 || m.pend[0].id != 9 {
		t.Fatalf("box %q, mentions %+v", m.in.Value(), m.pend)
	}
}

// A background refresh of the topics that fails says nothing and leaves the opening view alone.
func TestQuietTopicFailureSaysNothing(t *testing.T) {
	a := newActionModel(t)
	m := a.m()
	m.opening = "u1"
	a.set(m)
	a.send(topicsMsg{key: "u1", err: fmt.Errorf("x"), quiet: true})
	if m := a.m(); m.err != "" || m.opening != "u1" {
		t.Fatalf("err %q, opening %q", m.err, m.opening)
	}
}

// A message that could not be sent is not the one the server announces later with the same words (sent
// from the phone): it stays marked, the announced one is added.
func TestFailedLineIsNotTakenForTheServersCopy(t *testing.T) {
	ls := addLine([]line{{out: true, text: "ok", failed: true}}, line{id: 9, out: true, text: "ok"})
	if len(ls) != 2 || ls[0].id != 0 || !ls[0].failed {
		t.Fatalf("%+v", ls)
	}
}

// iTerm2/Sixel pictures are painted after a frame is written, and a move at the same zoom leaves the frame
// as it was (blank rows, same title), so Bubble Tea would skip it: the step asks for a repaint.
func TestZoomStepRepaintsRawPictures(t *testing.T) {
	a := newActionModel(t)
	m := a.m()
	m.viewer = &viewer{path: "p", pic: picture{id: 1, raw: "x", rows: []string{" "}}, zoom: 2}
	a.set(m)
	if cmd := a.send(zoomMsg{path: "p", pic: picture{id: 2, raw: "y", rows: []string{" "}}, zoom: 2, cx: 0.7, cy: 0.5}); cmd == nil {
		t.Fatal("a moved raw picture needs the screen written again")
	}
	if cmd := a.send(zoomMsg{path: "p", pic: picture{id: 3, rows: []string{"█"}}, zoom: 2, cx: 0.8, cy: 0.5}); cmd != nil {
		t.Fatal("a picture drawn in the frame itself needs nothing more")
	}
}

// A reaction is drawn when it is given. It used to wait for the answer, and an answer without reactions made the
// whole page be read again (a second request), which moved the view. A refused one is taken back.
func TestReactionIsDrawnAtOnceWithoutReload(t *testing.T) {
	a := newActionModel(t)
	a.selectMsg(t, 6)
	a.key("r")
	cmd := a.key("4") // 🔥: the request has not run yet
	if got := a.m().lines()[1].reacts; len(got) != 1 || got[0] != (reaction{"🔥", 1, true}) {
		t.Fatalf("the reaction must be drawn before the answer: %+v", got)
	}
	next := a.send(cmd()) // an answer that carries no reactions
	if got := a.m().lines()[1].reacts; len(got) != 1 || got[0] != (reaction{"🔥", 1, true}) {
		t.Fatalf("the reaction must stay: %+v", got)
	}
	after := make(chan tea.Msg, 1)
	go func() { after <- next() }()
	select {
	case msg := <-after: // a batch = the notice and a request; the notice alone is a 6 s timer
		t.Fatalf("only the notice may follow, the chat must not be read again: %T", msg)
	case <-time.After(100 * time.Millisecond):
	}
	a.rec.err = tgerr.New(400, "REACTION_INVALID")
	a.key("r")
	a.run(a.key("1")) // 👍 is refused
	if got := a.m().lines()[1].reacts; len(got) != 1 || got[0] != (reaction{"🔥", 1, true}) {
		t.Fatalf("a refused reaction must be taken back: %+v", got)
	}
}

func TestReacted(t *testing.T) {
	was := []reaction{{"👍", 2, true}, {"🔥", 1, false}}
	if got := reacted(was, "🔥"); len(got) != 2 || got[0] != (reaction{"👍", 1, false}) || got[1] != (reaction{"🔥", 2, true}) {
		t.Fatalf("another one replaces yours: %+v", got)
	}
	if got := reacted([]reaction{{"👍", 1, true}}, ""); len(got) != 0 {
		t.Fatalf("taking the only one back leaves none: %+v", got)
	}
	if was[0] != (reaction{"👍", 2, true}) {
		t.Fatal("the old reactions must not be changed: they are put back when the request fails")
	}
}

// Reading the open chat again (after a forward, a sent file, a sender whose name was unknown) must leave the view
// where the user reads: it went back to "Tin chưa đọc", or to the end.
func TestReloadKeepsThePlace(t *testing.T) {
	m := newTestModel(t)
	m.api = tg.NewClient(&recorder{})
	a := &actionModel{mm: m}
	a.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	a.send(chatsMsg{chats: []chat{{key: "u1", title: "Đạt", unread: 40, peer: &tg.InputPeerUser{UserID: 1}}}})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	var ls []line
	for i := 1; i <= 60; i++ {
		ls = append(ls, line{id: i, from: "Đạt", text: fmt.Sprint("tin ", i), at: time.Now()})
	}
	a.send(histMsg{mk: "u1", key: "u1", lines: ls})
	if a.m().vp.AtBottom() || a.m().newRow < 0 {
		t.Fatal("a chat with more unread messages than fit starts at its unread line")
	}
	again := histMsg{mk: "u1", key: "u1", lines: append(ls[10:len(ls):len(ls)], line{id: 61, from: "Bạn", out: true, text: "tệp", at: time.Now()})}
	end := a.m()
	end.vp.GotoBottom()
	a.set(end)
	a.send(again)
	if !a.m().vp.AtBottom() {
		t.Fatal("a view at its end must stay there")
	}
	up := a.m()
	up.vp.SetYOffset(up.lineAt[19]) // message 30 at the top (the page starts at 11)
	a.set(up)
	if a.m().vp.AtBottom() {
		t.Fatal("the test should read above the end")
	}
	a.send(histMsg{mk: "u1", key: "u1", lines: ls}) // a page that starts elsewhere
	if got := a.m(); got.vp.YOffset != got.lineAt[29] {
		t.Fatalf("message 30 should still be at the top: row %d, it is at %d", got.vp.YOffset, got.lineAt[29])
	}
}

// Somebody tags you: the list shows that message until it is seen, also after others wrote.
func TestMentionStaysInTheListPreview(t *testing.T) {
	a := newActionModel(t)
	from := func(id int, text string, tag bool) newMsg {
		return newMsg{key: "c7", title: "Nhóm dev", peer: &tg.InputPeerChannel{ChannelID: 7},
			line: line{id: id, from: "Lan Anh", sender: "u8", text: text, mentioned: tag, at: time.Now()}}
	}
	a.send(from(70, "@khoi xem PR giúp", true))
	a.send(from(71, "tiện thể ăn gì", false))
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "Lan: @khoi xem PR giúp") || strings.Contains(v, "Lan: tiện thể ăn gì") {
		t.Fatalf("the list should show the message that tags you:\n%s", v)
	}
	i := a.m().index("c7")
	open := a.m()
	open.mentionReadCmd(&open.chats[i])
	a.set(open)
	if v := ansi.Strip(a.m().View()); !strings.Contains(v, "Lan: tiện thể ăn gì") {
		t.Fatalf("once seen, the newest message is back:\n%s", v)
	}
}
