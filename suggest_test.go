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

// suggestModel is a group with eight members suggested for "@h".
func suggestModel(t *testing.T) *actionModel {
	t.Helper()
	a := newGroupModel(t, "c9", &tg.InputPeerChannel{ChannelID: 9, AccessHash: 1})
	a.send(histMsg{mk: "c9", key: "c9", lines: []line{{id: 1, from: "Lan", sender: "u3", text: "chào", at: time.Now()}}})
	a.typeText("nhờ @h")
	var us []member
	for i := 1; i <= 8; i++ {
		us = append(us, member{int64(i), 1, fmt.Sprintf("Hà %d", i), fmt.Sprintf("ha_so_%d", i)})
	}
	us[1].username = "" // can only be mentioned through an entity
	a.m2(func(m *model) tea.Cmd { m.setCandidates(us); return nil })
	return a
}

// screenRow is the row of the frame that has text in the message pane, -1 when none.
func screenRow(m *model, text string) int {
	for y, r := range strings.Split(ansi.Strip(m.View()), "\n") {
		if strings.Contains(ansi.TruncateLeft(r, m.side+1, ""), text) {
			return y
		}
	}
	return -1
}

func TestSuggestionsAreAListOverTheBox(t *testing.T) {
	a := suggestModel(t)
	m := a.m()
	frameOK(t, *m)
	first, last, box := screenRow(m, "Hà 1"), screenRow(m, "Hà 6"), screenRow(m, "╭")
	if first < 0 || last != first+pickRows-1 || box != last+1 || screenRow(m, "Hà 7") >= 0 {
		t.Fatalf("six names, one per row, right above the box: rows %d…%d, box %d\n%s", first, last, box, plainView(m))
	}
	if r := strings.Split(plainView(m), "\n")[first]; !strings.Contains(r, "@ha_so_1") {
		t.Fatalf("the username is on the same row: %q", r)
	}
	if h := ansi.Strip(m.hints(100)); !strings.Contains(h, "chèn") || strings.Contains(h, "gửi") {
		t.Fatalf("the keys of the list are in the bottom row: %q", h)
	}
	h := m.vp.Height
	for range 6 {
		a.send(tea.KeyMsg{Type: tea.KeyDown})
	}
	if m = a.m(); screenRow(m, "Hà 7") != last || screenRow(m, "Hà 1") >= 0 {
		t.Fatalf("the list follows the choice:\n%s", plainView(m))
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	if m = a.m(); m.vp.Height != h || screenRow(m, "Hà 7") >= 0 || m.in.Value() != "nhờ @h" || m.cur != "c9" {
		t.Fatalf("Esc closes the list and nothing else; the messages do not move (%d → %d rows)", h, m.vp.Height)
	}
}

func TestSuggestionsWithTheMouse(t *testing.T) {
	a := suggestModel(t)
	x, y := a.m().side+10, screenRow(a.m(), "Hà 3")
	a.send(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionMotion})
	if m := a.m(); m.msel != 2 || screenRow(m, "Hà 3") != y {
		t.Fatalf("the row under the mouse is the choice, and stays there: %d", m.msel)
	}
	for range 9 {
		a.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	}
	if m := a.m(); m.msel != 7 {
		t.Fatalf("the wheel goes down the list and stops at its end: %d", m.msel)
	}
	clickAt(a.send, x, screenRow(a.m(), "Hà 4"))
	if m := a.m(); m.in.Value() != "nhờ @ha_so_4 " || len(m.mc) != 0 || m.browse || !m.in.Focused() {
		t.Fatalf("a click writes the name: %q, browse %v", m.in.Value(), m.browse)
	}

	// a click beside the list is an ordinary one, and does not write a name
	b := suggestModel(t)
	clickAt(b.send, b.m().side+4, b.m().msgY()+2)
	if m := b.m(); m.in.Value() != "nhờ @h" || !m.browse {
		t.Fatalf("box %q, browse %v", m.in.Value(), m.browse)
	}
	if screenRow(b.m(), "Hà 1") >= 0 {
		t.Fatal("while a message is selected the keys are for it: the list is not shown")
	}
}

func TestCommandsAndEmojiUseTheSameList(t *testing.T) {
	a := botModel(t, nil)
	a.run(a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")}))
	a.send(cmdsMsg{key: "u1", cmds: []botCmd{{"/start", "Bắt đầu"}, {"/help", "Trợ giúp"}}})
	y := screenRow(a.m(), "/help")
	if y < 0 || !strings.Contains(strings.Split(plainView(a.m()), "\n")[y], "Trợ giúp") || screenRow(a.m(), "/start") != y-1 {
		t.Fatalf("commands:\n%s", plainView(a.m()))
	}
	frameOK(t, *a.m())
	clickAt(a.send, a.m().side+10, y)
	if got := a.m().in.Value(); got != "/help " {
		t.Fatalf("box %q", got)
	}

	b := newActionModel(t)
	b.send(tea.KeyMsg{Type: tea.KeyEsc})
	b.typeText("ok :ha")
	frameOK(t, *b.m())
	if y = screenRow(b.m(), "😂"); y < 0 {
		t.Fatalf("emoji:\n%s", plainView(b.m()))
	}
	clickAt(b.send, b.m().side+10, y)
	if got := b.m().in.Value(); got != "ok 😂" {
		t.Fatalf("box %q", got)
	}
}

// The list never covers more than the messages: in a low window it is shorter, and the frame stays whole.
func TestSuggestionsInASmallWindow(t *testing.T) {
	a := suggestModel(t)
	for h := 6; h <= 20; h++ {
		for _, w := range []int{40, 60, 100} {
			a.send(tea.WindowSizeMsg{Width: w, Height: h})
			frameOK(t, *a.m())
		}
	}
}

// A name that will reach the person is coloured in the box; a word that only looks like one is not.
func TestTaggedNamesAreColoured(t *testing.T) {
	a := newGroupModel(t, "c9", &tg.InputPeerChannel{ChannelID: 9, AccessHash: 1})
	tinted := func(s string) bool { return strings.Contains(strings.Join(a.m().in.View(), "\n"), ink(cAccent, s)) }
	a.typeText("@kh")
	if tinted("@kh") {
		t.Fatal("still typing: nobody is tagged yet")
	}
	a.send(tea.KeyMsg{Type: tea.KeyTab})
	a.typeText("và @")
	a.send(tea.KeyMsg{Type: tea.KeyDown})
	a.send(tea.KeyMsg{Type: tea.KeyEnter}) // Hà, who has no username
	for _, r := range "với x@khoinv @khoinvx @KhoiNV" {
		a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if !tinted("@khoinv") || !tinted("@Hà") || !tinted("@KhoiNV") || tinted("@khoinvx") {
		t.Fatalf("box %q", a.m().in.View())
	}
	if n := strings.Count(strings.Join(a.m().in.View(), "\n"), seq('f', cAccent)); n != 3 {
		t.Fatalf("%d names coloured, want 3 (not the e-mail address): %q", n, a.m().in.View())
	}
	r, c := a.m().in.Cursor()
	if want := ansi.StringWidth("@khoinv và @Hà với x@khoinv @khoinvx @KhoiNV"); r != 0 || c != want {
		t.Fatalf("the colours moved the cursor: %d,%d want 0,%d", r, c, want)
	}
	a.typeText("z") // no longer that name
	if tinted("@KhoiNV") {
		t.Fatal("the word changed: it is not that person any more")
	}
	frameOK(t, *a.m())
}

func callback(s string) tg.KeyboardInlineButton {
	return tg.KeyboardInlineButton{Text: s, Type: &tg.InlineButtonTypeCallback{Data: []byte(s)}}
}

func TestBotButtonsAreOutlined(t *testing.T) {
	a := botModel(t, &tg.ReplyInlineMarkup{Rows: []tg.KeyboardInlineButtonRow{
		inlineRow(callback("Xem")), inlineRow(callback("Duyệt"), callback("Từ chối")), inlineRow(callback("Một"), callback("Hai")),
	}})
	m := a.m()
	frameOK(t, *m)
	want := []string{ // neighbours share the border between them: no gaps
		"╭───────────────────╮",
		"│        Xem        │",
		"├─────────┬─────────┤",
		"│  Duyệt  │ Từ chối │",
		"├─────────┼─────────┤",
		"│   Một   │   Hai   │",
		"╰─────────┴─────────╯",
	}
	rows, y0 := strings.Split(plainView(m), "\n"), screenRow(m, "Xem")-1
	for i, w := range want {
		if got := strings.TrimSpace(ansi.TruncateLeft(rows[y0+i], m.side+1, "")); got != w {
			t.Fatalf("row %d: %q, want %q\n%s", i, got, w, plainView(m))
		}
	}

	// the button under the mouse has its whole border in the accent colour, the others keep theirs
	x, y := botCell(t, m, "Duyệt")
	a.send(tea.MouseMsg{X: x + 1, Y: y0 + 3, Action: tea.MouseActionMotion})
	for i, w := range []string{"├─────────┬", "│", "├─────────┼"} {
		if row := strings.Split(a.m().View(), "\n")[y0+2+i]; !strings.Contains(row, seq('f', cAccent)+w) {
			t.Fatalf("hover, row %d: %q lacks the accent %q", i, row, w)
		}
	}
	if clickAt(a.send, x, y); !a.m().pressing {
		t.Fatal("the border is part of the button")
	}
}

func TestBotButtonsInNarrowWindows(t *testing.T) {
	var many []tg.KeyboardInlineButton
	for i := range 8 {
		many = append(many, callback(fmt.Sprintf("nút số %d", i)))
	}
	a := botModel(t, &tg.ReplyInlineMarkup{Rows: []tg.KeyboardInlineButtonRow{inlineRow(many...), inlineRow(callback("một"))}})
	for w := 40; w <= 130; w += 9 {
		a.send(tea.WindowSizeMsg{Width: w, Height: 30})
		frameOK(t, *a.m())
	}
}

// keyboardModel is a bot's chat with a keyboard of n rows ("nút 1", …) and enough messages to scroll.
func keyboardModel(t *testing.T, n int) *actionModel {
	t.Helper()
	mk := &tg.ReplyKeyboardMarkup{}
	for i := 1; i <= n; i++ {
		mk.Rows = append(mk.Rows, tg.KeyboardButtonRow{Buttons: []tg.KeyboardButton{{Text: fmt.Sprintf("nút %d", i), Type: &tg.ButtonTypeDefault{}}}})
	}
	a := botModel(t, mk)
	ls := a.m().lines()
	for i := range 40 {
		ls = append(ls, line{id: 10 + i, from: "Bot", sender: "u1", text: fmt.Sprintf("tin thứ %d", i), at: time.Now()})
	}
	a.send(histMsg{mk: "u1", key: "u1", lines: ls})
	return a
}

func TestBotKeyboardStaysAboveTheBox(t *testing.T) {
	a := keyboardModel(t, 2)
	m := a.m()
	frameOK(t, *m)
	box, last := screenRow(m, "Nhắn tin"), screenRow(m, "nút 2")
	if last != box-3 || screenRow(m, "tin thứ 39") < 0 { // the button's border, the box's border
		t.Fatalf("the keyboard is right above the box and the last message above it:\n%s", plainView(m))
	}
	a.m2(func(m *model) tea.Cmd { m.vp.GotoTop(); return nil })
	if m = a.m(); screenRow(m, "nút 2") != last || screenRow(m, "tin thứ 39") >= 0 {
		t.Fatalf("it stays while the messages scroll:\n%s", plainView(m))
	}

	// folded and opened again
	a.m2(func(m *model) tea.Cmd { m.vp.GotoBottom(); return nil })
	h, y := a.m().vp.Height, screenRow(a.m(), "Bàn phím của bot")
	clickAt(a.send, a.m().side+6, y)
	if m = a.m(); screenRow(m, "nút 1") >= 0 || m.vp.Height != h+5 || screenRow(m, "Bàn phím của bot") != box-2 || !m.vp.AtBottom() {
		t.Fatalf("folded, only its title is left and the messages get the room (%d → %d):\n%s", h, m.vp.Height, plainView(m))
	}
	if y := screenRow(m, "Bàn phím của bot"); screenRow(m, "tin thứ 39") != y-1 {
		t.Fatalf("the last message comes down with it, no empty rows:\n%s", plainView(m))
	}
	frameOK(t, *m)
	clickAt(a.send, a.m().side+6, screenRow(a.m(), "Bàn phím của bot"))
	if m = a.m(); screenRow(m, "nút 1") < 0 || m.vp.Height != h || !m.vp.AtBottom() {
		t.Fatalf("opened again:\n%s", plainView(m))
	}

	// it belongs to its chat
	a.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	if m = a.m(); m.cur == "u1" || screenRow(m, "Bàn phím của bot") >= 0 || m.vp.Height != h+6 {
		t.Fatalf("another chat has no keyboard:\n%s", plainView(m))
	}
}

func TestLongBotKeyboardScrolls(t *testing.T) {
	a := keyboardModel(t, 12)
	m := a.m()
	frameOK(t, *m)
	if m.vp.Height < kbRoom || screenRow(m, "nút 1") < 0 || screenRow(m, "nút 12") >= 0 {
		t.Fatalf("a long keyboard leaves room for the messages:\n%s", plainView(m))
	}
	x, y := a.m().side+10, screenRow(m, "nút 1")
	for range 20 {
		a.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	}
	m = a.m()
	frameOK(t, *m)
	if y = screenRow(m, "nút 12"); y < 0 {
		t.Fatalf("the wheel reaches its end:\n%s", plainView(m))
	}
	a.run(clickAt(a.send, x, y))
	if req, ok := a.rec.last(t).(*tg.MessagesSendMessageRequest); !ok || req.Message != "nút 12" {
		t.Fatalf("a scrolled button sends its own text: %+v", a.rec.last(t))
	}
	for h := 6; h <= 40; h++ {
		a.send(tea.WindowSizeMsg{Width: 90, Height: h})
		frameOK(t, *a.m())
	}
}

// In a wide window the buttons are as wide as their labels ask for: stretched over the whole pane, two labels
// next to each other were half a screen apart.
func TestBotKeyboardIsAsWideAsItsLabels(t *testing.T) {
	key := func(s string) tg.KeyboardButton { return tg.KeyboardButton{Text: s, Type: &tg.ButtonTypeDefault{}} }
	a := botModel(t, &tg.ReplyKeyboardMarkup{Rows: []tg.KeyboardButtonRow{
		{Buttons: []tg.KeyboardButton{key("📍 Chấm công")}},
		{Buttons: []tg.KeyboardButton{key("Xin nghỉ phép"), key("Xem hồ sơ")}},
	}})
	a.send(tea.WindowSizeMsg{Width: 158, Height: 36})
	m := a.m()
	frameOK(t, *m)
	rows := strings.Split(plainView(m), "\n")
	pane := func(label string) string {
		return strings.TrimSpace(ansi.TruncateLeft(rows[screenRow(m, label)], m.side+1, ""))
	}
	one, two := pane("Chấm công"), pane("Xin nghỉ phép")
	if want := 2*(ansi.StringWidth("Xin nghỉ phép")+3) + 1; ansi.StringWidth(two) != want || ansi.StringWidth(one) != want {
		t.Fatalf("rows of %d and %d cells, want %d:\n%s\n%s", ansi.StringWidth(one), ansi.StringWidth(two), want, one, two)
	}
	if x, y := botCell(t, m, "Xem hồ sơ"); m.kbAt(m.w-10, y) != "" || m.kbAt(x, y) == "" {
		t.Fatal("beside the buttons there is nothing to click")
	}
	if head := pane("Bàn phím của bot"); !strings.HasSuffix(head, "──") {
		t.Fatalf("a line sets the keyboard apart from the last message: %q", head)
	}
}
