package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// botModel is a private chat with a bot whose newest message (id 7) carries markup.
func botModel(t *testing.T, markup tg.ReplyMarkupClass) *actionModel {
	t.Helper()
	a := newActionModel(t)
	m := a.m()
	m.chats[m.index("u1")].bot = true
	a.set(m)
	msg := &tg.Message{ID: 7, Message: "Bạn chọn gì?", ReplyMarkup: markup}
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 7, from: "Bot", sender: "u1", text: msg.Message, at: time.Now(), msg: msg}}})
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // leaves browsing
	return a
}

// botCell is a screen cell inside the button with that label.
func botCell(t *testing.T, m *model, label string) (x, y int) {
	t.Helper()
	for _, l := range m.links {
		if addr, ok := strings.CutPrefix(l.url, botURL); ok {
			if b, _, ok := m.botAt(addr); ok && b.label == label {
				return m.side + 1 + l.x0 + 1, m.msgY() + l.row - m.vp.YOffset
			}
		}
	}
	for y := m.msgY() + m.vp.Height; y < m.barY(); y++ { // the bot's keyboard above the box
		for x := m.side + 1; x < m.w; x++ {
			if addr, ok := strings.CutPrefix(m.kbAt(x, y), botURL); ok {
				if b, _, ok := m.botAt(addr); ok && b.label == label {
					return x, y
				}
			}
		}
	}
	t.Fatalf("no button %q on screen: %+v", label, m.links)
	return 0, 0
}

func inlineRow(bs ...tg.KeyboardInlineButton) tg.KeyboardInlineButtonRow {
	return tg.KeyboardInlineButtonRow{Buttons: bs}
}

func TestBotButtonsUnderAMessage(t *testing.T) {
	a := botModel(t, &tg.ReplyInlineMarkup{Rows: []tg.KeyboardInlineButtonRow{
		inlineRow(
			tg.KeyboardInlineButton{Text: "Có", Type: &tg.InlineButtonTypeCallback{Data: []byte("y")}},
			tg.KeyboardInlineButton{Text: "Trang\x1b[2J", Type: &tg.InlineButtonTypeURL{URL: "https://example.com/p"}}),
		inlineRow(
			tg.KeyboardInlineButton{Text: "Mã", Type: &tg.InlineButtonTypeCopy{CopyText: "ABC"}},
			tg.KeyboardInlineButton{Text: "Ứng dụng", Type: &tg.InlineButtonTypeWebView{URL: "https://example.com/app"}}),
	}})
	m := a.m()
	if v := plainView(m); !strings.Contains(v, " Có ") || !strings.Contains(v, "Trang[2J ↗") || !strings.Contains(v, " Mã ") || strings.Contains(v, "\x1b[2J") {
		t.Fatalf("buttons not drawn (or drawn with the bot's control characters):\n%s", v)
	}
	frameOK(t, *m)

	// a callback button asks the bot, once
	x, y := botCell(t, m, "Có")
	cmd := clickAt(a.send, x, y)
	if cmd == nil || !a.m().pressing || a.m().browse {
		t.Fatalf("a click on a button presses it (and does not select the message): cmd %v pressing %v browse %v", cmd != nil, a.m().pressing, a.m().browse)
	}
	if again := clickAt(a.send, x, y); again != nil {
		t.Fatal("a second click while the bot has not answered must not press again")
	}
	a.run(cmd)
	req, ok := a.rec.last(t).(*tg.MessagesGetBotCallbackAnswerRequest)
	if !ok || req.MsgID != 7 || string(req.Data) != "y" {
		t.Fatalf("request %T %+v", a.rec.last(t), req)
	}
	if a.m().pressing || a.m().note != "" {
		t.Fatalf("the answer ends the press: pressing %v note %q", a.m().pressing, a.m().note)
	}

	// what the bot answers
	a.send(pressedMsg{mk: "u1", ans: &tg.MessagesBotCallbackAnswer{Message: "Đã ghi nhận"}})
	if !strings.Contains(plainView(a.m()), "Đã ghi nhận") || a.m().menu != nil {
		t.Fatal("a short answer is a notice")
	}
	a.send(pressedMsg{mk: "u1", ans: &tg.MessagesBotCallbackAnswer{Alert: true, Message: "Hết hạn rồi"}})
	if a.m().menu == nil || !strings.Contains(plainView(a.m()), "Hết hạn rồi") {
		t.Fatal("an alert is a box that stays")
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc}) // closes the alert (one more would close the chat)
	if a.m().menu != nil || a.m().cur != "u1" {
		t.Fatal("Esc closes the alert only")
	}
	a.send(pressedMsg{mk: "u1", err: tgerr.New(400, errBotTimeout)})
	if a.m().err != "bot không trả lời" {
		t.Fatalf("err %q", a.m().err)
	}

	// an address button opens it, and the title bar says where it goes while the mouse is over it
	var opened, copied string
	oldO, oldC := openURL, clipboard
	openURL, clipboard = func(u string) error { opened = u; return nil }, func(s string) { copied = s }
	defer func() { openURL, clipboard = oldO, oldC }()
	m = a.m()
	x, y = botCell(t, m, "Trang[2J ↗")
	a.send(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionMotion})
	if v := plainView(a.m()); !strings.Contains(v, "↗ https://example.com/p") {
		t.Fatalf("hover should show the address:\n%s", v)
	}
	a.run(clickAt(a.send, x, y))
	if opened != "https://example.com/p" {
		t.Fatalf("opened %q", opened)
	}
	x, y = botCell(t, a.m(), "Có")
	a.send(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionMotion})
	if v := plainView(a.m()); strings.Contains(v, "↗") && strings.Contains(v, "↗ "+botURL) {
		t.Fatal("the app's own address of a button is not for the title bar")
	}
	x, y = botCell(t, a.m(), "Mã")
	a.run(clickAt(a.send, x, y))
	if copied != "ABC" {
		t.Fatalf("copied %q", copied)
	}
	n := a.rec.count()
	x, y = botCell(t, a.m(), "Ứng dụng")
	clickAt(a.send, x, y) // the command it returns only ends the notice later
	if a.rec.count() != n || opened != "https://example.com/p" || !strings.Contains(a.m().toast, "cần ứng dụng Telegram") {
		t.Fatal("a mini-app button only says that it needs the Telegram app")
	}
}

// The bot's own keyboard sits above the message box; a button sends its text exactly as the bot wrote it
// (bots compare it), leaves the message box alone, and a single-use keyboard goes away.
func TestBotKeyboardSendsItsText(t *testing.T) {
	row := tg.KeyboardButtonRow{Buttons: []tg.KeyboardButton{
		{Text: "**Có**", Type: &tg.ButtonTypeDefault{}},
		{Text: "Số điện thoại", Type: &tg.ButtonTypeRequestPhone{}},
	}}
	a := botModel(t, &tg.ReplyKeyboardMarkup{SingleUse: true, Rows: []tg.KeyboardButtonRow{row}})
	a.typeText("nháp")
	m := a.m()
	frameOK(t, *m)
	x, y := botCell(t, m, "Số điện thoại")
	n := a.rec.count()
	clickAt(a.send, x, y)
	if a.rec.count() != n || a.m().toast == "" {
		t.Fatal("a button that asks for the phone number must send nothing, and say why")
	}
	x, y = botCell(t, a.m(), "**Có**")
	a.run(clickAt(a.send, x, y))
	req, ok := a.rec.last(t).(*tg.MessagesSendMessageRequest)
	if !ok || req.Message != "**Có**" || len(req.Entities) != 0 {
		t.Fatalf("request %T %+v", a.rec.last(t), req)
	}
	m = a.m()
	if m.in.Value() != "nháp" {
		t.Fatalf("the draft was touched: %q", m.in.Value())
	}
	if strings.Contains(plainView(m), "Số điện thoại") || m.kbH != 0 {
		t.Fatal("a single-use keyboard stays after it was used")
	}
}

func TestKeyboardOf(t *testing.T) {
	kb := func(id int, mk tg.ReplyMarkupClass) line {
		return line{id: id, msg: &tg.Message{ID: id, ReplyMarkup: mk}}
	}
	show := &tg.ReplyKeyboardMarkup{Rows: []tg.KeyboardButtonRow{{Buttons: []tg.KeyboardButton{{Text: "a", Type: &tg.ButtonTypeDefault{}}}}}}
	sel := &tg.ReplyKeyboardMarkup{Selective: true, Rows: show.Rows}
	plain := line{id: 9}
	if l := keyboardOf([]line{kb(1, show), plain}, nil, true, 0); l == nil || l.id != 1 {
		t.Fatal("the keyboard stays on offer after later messages")
	}
	if keyboardOf([]line{kb(1, show), kb(2, &tg.ReplyKeyboardHide{})}, nil, true, 0) != nil {
		t.Fatal("a later message hides it")
	}
	if keyboardOf([]line{kb(1, show)}, nil, true, 1) != nil {
		t.Fatal("a used single-use keyboard is gone")
	}
	if keyboardOf([]line{kb(1, sel)}, nil, false, 0) != nil {
		t.Fatal("in a group a selective keyboard for somebody else is not ours")
	}
	mine := kb(1, sel)
	mine.mentioned = true
	if keyboardOf([]line{mine}, nil, false, 0) == nil {
		t.Fatal("a selective keyboard that mentions us is ours")
	}
	own := kb(1, show)
	own.out = true
	if keyboardOf([]line{own}, nil, true, 0) != nil {
		t.Fatal("our own message offers no keyboard")
	}
}

func TestBotCommandSuggestions(t *testing.T) {
	a := botModel(t, nil)
	cmd := a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	a.run(cmd)
	if _, ok := a.rec.last(t).(*tg.UsersGetFullUserRequest); !ok {
		t.Fatalf("typing / in a bot's chat asks for its commands: %T", a.rec.last(t))
	}
	n := a.rec.count()
	a.send(cmdsMsg{key: "u1", cmds: []botCmd{{"/start", "Bắt đầu"}, {"/help", "Trợ giúp"}, {"/huy", ""}}})
	if v := plainView(a.m()); !strings.Contains(v, "/start") || !strings.Contains(v, "Bắt đầu") || !strings.Contains(v, "/help") {
		t.Fatalf("the commands are suggested:\n%s", v)
	}
	frameOK(t, *a.m())
	a.typeText("h")
	if m := a.m(); len(m.cc) != 2 || m.cc[0].cmd != "/help" || a.rec.count() != n {
		t.Fatalf("typing narrows the list without asking again: %+v, requests %d → %d", m.cc, n, a.rec.count())
	}
	a.send(tea.KeyMsg{Type: tea.KeyDown})
	a.send(tea.KeyMsg{Type: tea.KeyTab})
	if m := a.m(); m.in.Value() != "/huy " || len(m.cc) != 0 {
		t.Fatalf("Tab writes the command: %q, bar %+v", m.in.Value(), m.cc)
	}

	// a command typed in full is sent by Enter at once; Esc closes the bar, not the chat
	m := a.m()
	m.in.SetValue("")
	a.set(m)
	a.typeText("/start")
	if len(a.m().cc) != 1 {
		t.Fatalf("setup: bar %+v", a.m().cc)
	}
	a.run(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
	if req, ok := a.rec.last(t).(*tg.MessagesSendMessageRequest); !ok || req.Message != "/start" || a.m().in.Value() != "" {
		t.Fatalf("Enter on a whole command sends it: %T, box %q", a.rec.last(t), a.m().in.Value())
	}
	a.typeText("/")
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	if m := a.m(); len(m.cc) != 0 || m.cur != "u1" {
		t.Fatalf("Esc closes the suggestions only: bar %+v, chat %q", m.cc, m.cur)
	}

	// not in a chat with a person
	a.send(tea.KeyMsg{Type: tea.KeyBackspace})
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	n = a.rec.count()
	a.run(a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")}))
	for _, c := range a.rec.calls[len(a.rec.calls)-max(a.rec.count()-n, 0):] {
		if _, ok := c.(*tg.UsersGetFullUserRequest); ok {
			t.Fatal("a person has no commands to ask for")
		}
	}
}

func TestCommandsOfAGroupNameTheirBot(t *testing.T) {
	cs := commandsOf([]tg.BotInfo{
		{UserID: 5, Commands: []tg.BotCommand{{Command: "start", Description: "Bắt\nđầu"}}},
		{UserID: 6, Commands: []tg.BotCommand{{Command: "start", Description: "x"}}},
	}, usernames([]tg.UserClass{&tg.User{ID: 5, Username: "a_bot"}, &tg.UserEmpty{ID: 6}}))
	if len(cs) != 2 || cs[0] != (botCmd{"/start@a_bot", "Bắt đầu"}) || cs[1].cmd != "/start" {
		t.Fatalf("%+v", cs)
	}
	for val, want := range map[string]string{"/": "", "/st": "st", "/st art": "-", "x /st": "-", "": "-"} {
		q, ok := cmdToken(val, len([]rune(val)))
		if got := map[bool]string{true: q, false: "-"}[ok]; got != want {
			t.Errorf("cmdToken(%q) = %q, want %q", val, got, want)
		}
	}
}

// Pressing a button is named like a read (getBotCallbackAnswer) but must never be sent twice.
func TestButtonPressIsNotRepeated(t *testing.T) {
	if d := replyWithin(&tg.MessagesGetBotCallbackAnswerRequest{}); d != 0 {
		t.Fatalf("deadline %v: gotd would send the press again", d)
	}
	if replyWithin(&tg.MessagesGetHistoryRequest{}) == 0 {
		t.Fatal("reads keep their deadline")
	}
}
