package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// bot.go: what a bot adds to a chat. The buttons under its messages (inline keyboard), the keyboard it offers
// in place of typing (reply keyboard, fixed above the message box), and its commands, suggested after "/".

// botURL starts the address of a bot button in m.links: "bot:<message id>:<n>", n counting the buttons of that
// message row by row. Like a sender's name it is hovered and clicked through the link code and never leaves
// the app.
const botURL = "bot:"

const (
	pressWait = 30 * time.Second // how long a pressed button waits for the bot's answer

	errBotTimeout = "BOT_RESPONSE_TIMEOUT" // the bot did not answer the press in time
)

// botBtn is one button of a bot's keyboard.
type botBtn struct {
	label  string                   // what is drawn: cleaned, "↗" after it when it opens an address
	text   string                   // as the bot wrote it: a reply-keyboard button sends exactly this
	colour string                   // the bot's style for it (danger, success, primary)
	inline tg.InlineButtonTypeClass // what an inline button does; nil for a reply-keyboard button
	ask    tg.ButtonTypeClass       // what a reply-keyboard button asks for; nil for an inline one
}

func styleColour(s tg.KeyboardButtonStyle, ok bool) string {
	switch {
	case ok && s.BgDanger:
		return cErr
	case ok && s.BgSuccess:
		return cGood
	case ok && s.BgPrimary:
		return cAccent
	}
	return cFg
}

func label(text string, opens bool) string {
	s := flat(clean(text))
	if s == "" {
		s = "…"
	}
	if opens {
		s += " ↗"
	}
	return s
}

// botRows are the buttons of a message: inline says they belong under it, else they are the keyboard the bot
// offers for the answer. nil when the message has none.
func botRows(msg *tg.Message) (rows [][]botBtn, inline bool) {
	if msg == nil {
		return nil, false
	}
	switch mk := msg.ReplyMarkup.(type) {
	case *tg.ReplyInlineMarkup:
		for _, r := range mk.Rows {
			var row []botBtn
			for _, b := range r.Buttons {
				_, url := b.Type.(*tg.InlineButtonTypeURL)
				_, auth := b.Type.(*tg.InlineButtonTypeURLAuth)
				row = append(row, botBtn{label: label(b.Text, url || auth), text: b.Text, colour: styleColour(b.GetStyle()), inline: b.Type})
			}
			if len(row) > 0 {
				rows = append(rows, row)
			}
		}
		return rows, true
	case *tg.ReplyKeyboardMarkup:
		for _, r := range mk.Rows {
			var row []botBtn
			for _, b := range r.Buttons {
				row = append(row, botBtn{label: label(b.Text, false), text: b.Text, colour: styleColour(b.GetStyle()), ask: b.Type})
			}
			if len(row) > 0 {
				rows = append(rows, row)
			}
		}
	}
	return rows, false
}

// hasInline says whether buttons are drawn under l.
func hasInline(l *line) bool {
	if l == nil || l.gone || l.msg == nil || l.msg.ReplyMarkup == nil {
		return false
	}
	rows, inline := botRows(l.msg)
	return inline && len(rows) > 0
}

const btnH = 2 // rows a row of buttons takes: the border above it and the labels; the last border comes on top

// botRowsWidth is how wide the rows of buttons want to be, at most w: every button of the fullest row as wide as
// its widest label, with a blank on each side.
func botRowsWidth(rows [][]botBtn, w int) int {
	total := 0
	for _, row := range rows {
		each := 0
		for _, b := range row {
			each = max(each, ansi.StringWidth(b.label))
		}
		total = max(total, len(row)*(each+3)+1)
	}
	return min(total, w)
}

// drawBotRows draws the rows of buttons as a grid w columns wide: the buttons of a row are equally wide and
// neighbours share the border between them. The spans say where they are (row counted from the first one drawn,
// columns from its start) and carry addr plus the button's number, counted from n.
func drawBotRows(rows [][]botBtn, w, n int, addr, hover string) (out []string, spans []linkSpan) {
	type cell struct {
		x0, x1 int // its left and right border
		line   string
	}
	// lines draws one border row: above are the buttons over it, below those under it
	lines := func(above, below []cell) string {
		var b strings.Builder
		was := ""
		for x := range w {
			col, up, down := cBorder, false, false
			for _, c := range slices.Concat(above, below) {
				if x >= c.x0 && x <= c.x1 && (col == cBorder || c.line == cAccent) { // the button under the mouse wins a shared border, then a coloured one
					col = c.line
				}
			}
			for _, c := range above {
				up = up || x == c.x0 || x == c.x1
			}
			for _, c := range below {
				down = down || x == c.x0 || x == c.x1
			}
			if col != was {
				b.WriteString(seq('f', col))
				was = col
			}
			b.WriteString(corner(up, down, x > 0, x < w-1))
		}
		return b.String() + "\x1b[0m"
	}
	var above []cell
	for _, row := range rows {
		var cells []cell
		var mid strings.Builder
		for i, bt := range row {
			c := cell{i * (w - 1) / len(row), (i + 1) * (w - 1) / len(row), cBorder}
			url, text := addr+strconv.Itoa(n), ink
			if bt.colour != cFg { // the bot asked for a colour
				c.line = bt.colour
			}
			if url == hover {
				c.line, text = cAccent, inkB
			}
			left := c.line
			if i > 0 && (c.line == cBorder || cells[i-1].line == cAccent) {
				left = cells[i-1].line
			}
			in := max(c.x1-c.x0-1, 0)
			label := cut(bt.label, max(in-2, min(in, 1)))
			pad := (in - ansi.StringWidth(label)) / 2
			mid.WriteString(ink(left, "│") + strings.Repeat(" ", max(pad, 0)) + text(bt.colour, label) + strings.Repeat(" ", max(in-pad-ansi.StringWidth(label), 0)))
			cells = append(cells, c)
			for r := range btnH {
				spans = append(spans, linkSpan{len(out) + r, c.x0, c.x1, url})
			}
			n++
		}
		out = append(out, lines(above, cells), mid.String()+ink(cells[len(cells)-1].line, "│"))
		above = cells
	}
	if len(rows) > 0 {
		out = append(out, lines(above, nil))
	}
	return out, spans
}

// corner is the border character that joins lines going up, down, left and right.
func corner(up, down, left, right bool) string {
	switch {
	case !up && !down:
		return "─"
	case up && down && left && right:
		return "┼"
	case up && down && right:
		return "├"
	case up && down:
		return "┤"
	case down && left && right:
		return "┬"
	case up && left && right:
		return "┴"
	case down && right:
		return "╭"
	case down:
		return "╮"
	case right:
		return "╰"
	}
	return "╯"
}

// The keyboard a bot offers stays above the message box, under a title row that folds it.

const (
	kbRoom  = 8     // rows the messages keep: a keyboard takes only what is left
	kbTitle = "kb:" // the address of the title row, as if it were a button
)

// setKeyboard finds the keyboard on offer in the open view (nil: none) and makes room for it.
func (m *model) setKeyboard(l *line) {
	id, had := 0, m.kbID
	var rows [][]botBtn
	if l != nil {
		id = l.id
		rows, _ = botRows(l.msg)
	}
	if id != had {
		m.kbTop = 0
	}
	if len(rows) == 0 && len(m.kbRows) == 0 {
		return
	}
	m.kbID, m.kbRows = id, rows
	bottom := m.vp.AtBottom()
	m.layout()
	if bottom {
		m.vp.GotoBottom()
	}
}

// fitKeyboard decides how many rows of buttons are shown when free rows are left for them and the messages.
func (m *model) fitKeyboard(free int) {
	m.kbShown, m.kbH = 0, 0
	if free -= kbRoom; len(m.kbRows) == 0 || free < 1 {
		return
	}
	if !m.kbFold[m.mk()] {
		m.kbShown = max(min(len(m.kbRows), (free-2)/btnH), 0)
	}
	m.kbTop = max(min(m.kbTop, len(m.kbRows)-m.kbShown), 0)
	if m.kbH = 1; m.kbShown > 0 {
		m.kbH += btnH*m.kbShown + 1
	}
}

func (m *model) foldKeyboard() {
	if m.kbFold == nil {
		m.kbFold = map[string]bool{}
	}
	mk, bottom := m.mk(), m.vp.AtBottom()
	m.kbFold[mk] = !m.kbFold[mk]
	m.layout()
	if bottom {
		m.vp.GotoBottom()
	}
}

// barY is the row under the messages and the keyboard: the row above the box when there is one, else the box.
func (m *model) barY() int { return m.msgY() + m.vp.Height + m.kbH }

// drawKeyboard draws the title row over w columns and the buttons, as wide as they need, under it; the spans are counted from the title row.
func (m *model) drawKeyboard(w int) (out []string, spans []linkSpan) {
	mark, more := "▾", ""
	switch {
	case m.kbFold[m.mk()]:
		mark = "▸"
	case m.kbShown == 0:
		more = "  ·  cửa sổ quá thấp"
	case m.kbShown < len(m.kbRows):
		more = "  ·  hàng " + strconv.Itoa(m.kbTop+1) + "–" + strconv.Itoa(m.kbTop+m.kbShown) + "/" + strconv.Itoa(len(m.kbRows)) + ", cuộn để xem thêm"
	}
	col := cMuted
	if m.hover == kbTitle {
		col = cFg
	}
	title := cut("Bàn phím của bot"+more, w-2)
	out = append(out, ink(cAccent, mark)+" "+ink(col, title)+" "+ink(cDivider, strings.Repeat("─", max(w-3-ansi.StringWidth(title), 0))))
	n := 0
	for _, r := range m.kbRows[:m.kbTop] {
		n += len(r)
	}
	drawn, at := drawBotRows(m.kbRows[m.kbTop:m.kbTop+m.kbShown], botRowsWidth(m.kbRows, w), n, botURL+strconv.Itoa(m.kbID)+":", m.hover)
	spans = append(spans, linkSpan{0, 0, w, kbTitle})
	for _, s := range at {
		s.row++
		spans = append(spans, s)
	}
	return append(out, drawn...), spans
}

// kbAt is the address of what is at a screen cell of the keyboard, "" when nothing.
func (m *model) kbAt(x, y int) string {
	r, c := y-m.msgY()-m.vp.Height, x-m.side-1-gutter
	if r < 0 || r >= m.kbH {
		return ""
	}
	_, spans := m.drawKeyboard(max(m.vp.Width-2*gutter, 1))
	for _, s := range spans {
		if s.row == r && c >= s.x0 && c < s.x1 {
			return s.url
		}
	}
	return ""
}

// kbMouse handles the wheel and the left button over the keyboard. Like the buttons of the box, one acts when the
// mouse is let go on it.
func (m *model) kbMouse(e tea.MouseMsg) tea.Cmd {
	url := m.kbAt(e.X, e.Y)
	switch {
	case e.Button == tea.MouseButtonWheelUp:
		m.kbTop = max(m.kbTop-1, 0)
	case e.Button == tea.MouseButtonWheelDown:
		m.kbTop = max(min(m.kbTop+1, len(m.kbRows)-m.kbShown), 0)
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft:
		m.kbDown = url
	case e.Action == tea.MouseActionRelease:
		down := m.kbDown
		if m.kbDown = ""; url == "" || url != down {
			return nil
		}
		if url == kbTitle {
			m.foldKeyboard()
			return nil
		}
		return m.pressBot(strings.TrimPrefix(url, botURL))
	}
	return nil
}

// keyboardOf is the message whose reply keyboard is on offer: the newest one from somebody else that says
// anything about keyboards, when what it says is "here is one" (a later "hide it" ends it, and so does using a
// single-use one: used is that message's id). In a group a selective keyboard is only for those it addresses
// (byID: the loaded lines by id, as render already has them).
func keyboardOf(ls []line, byID map[int]*line, private bool, used int) *line {
	for i := len(ls) - 1; i >= 0; i-- {
		l := &ls[i]
		if l.out || l.gone || l.msg == nil || l.msg.ReplyMarkup == nil {
			continue
		}
		switch mk := l.msg.ReplyMarkup.(type) {
		case *tg.ReplyKeyboardMarkup:
			if t := byID[l.replyTo]; mk.Selective && !private && !l.mentioned && (t == nil || !t.out) {
				continue // for somebody else
			}
			if l.id == used || l.id == 0 {
				return nil
			}
			return l
		case *tg.ReplyKeyboardHide, *tg.ReplyKeyboardForceReply:
			return nil
		}
	}
	return nil
}

// inApp says that a link's address is the app's own: a sender's name, a bot's button, the title of
// its keyboard, a poll's option.
func inApp(url string) bool {
	return strings.HasPrefix(url, senderURL) || strings.HasPrefix(url, botURL) || strings.HasPrefix(url, pollURL) || url == kbTitle
}

// hoverText is what the title bar says about the link under the mouse: its address, for a bot's button the
// address it opens, and nothing for a name or a button that opens none (their addresses are the app's own).
func (m model) hoverText() string {
	addr, bot := strings.CutPrefix(m.hover, botURL)
	if !bot {
		if inApp(m.hover) {
			return ""
		}
		return m.hover
	}
	if b, _, ok := m.botAt(addr); ok {
		switch k := b.inline.(type) {
		case *tg.InlineButtonTypeURL:
			return flat(clean(k.URL))
		case *tg.InlineButtonTypeURLAuth:
			return flat(clean(k.URL))
		}
	}
	return ""
}

// botAt finds the button an address names, with its message.
func (m *model) botAt(addr string) (botBtn, line, bool) {
	ids, ns, _ := strings.Cut(addr, ":")
	id, _ := strconv.Atoi(ids)
	n, err := strconv.Atoi(ns)
	i := indexOfID(m.lines(), id)
	if id == 0 || err != nil || n < 0 || i < 0 {
		return botBtn{}, line{}, false
	}
	l := m.lines()[i]
	rows, _ := botRows(l.msg)
	for _, row := range rows {
		if n < len(row) {
			return row[n], l, true
		}
		n -= len(row)
	}
	return botBtn{}, line{}, false
}

// pressedMsg is the bot's answer to a pressed button of view mk.
type pressedMsg struct {
	mk  string
	ans *tg.MessagesBotCallbackAnswer
	err error
}

const needsApp = "Nút này cần ứng dụng Telegram (chưa làm được trong terminal)"

// pressBot does what the button at addr is for.
func (m *model) pressBot(addr string) tea.Cmd {
	c := m.curChat()
	b, l, ok := m.botAt(addr)
	if c == nil || !ok {
		return nil
	}
	if b.inline == nil { // the bot's keyboard: the button is typed for you
		if _, plain := b.ask.(*tg.ButtonTypeDefault); !plain {
			return m.toastCmd(needsApp)
		}
		if mk, ok := l.msg.ReplyMarkup.(*tg.ReplyKeyboardMarkup); ok && mk.SingleUse {
			if m.kbUsed == nil {
				m.kbUsed = map[string]int{}
			}
			m.kbUsed[m.mk()] = l.id
		}
		rt := 0
		if c.key[0] != 'u' { // in a group the answer goes to the message that offered the keyboard
			rt = l.id
		}
		m.err, m.note = "", ""
		return m.post(c, b.text, nil, nil, nil, rt)
	}
	switch k := b.inline.(type) {
	case *tg.InlineButtonTypeCallback:
		if k.RequiresPassword || m.api == nil {
			return m.toastCmd(needsApp)
		}
		if m.pressing { // one press at a time: a double click must not confirm something twice
			return nil
		}
		m.pressing = true
		m.err, m.note = "", pressNote
		ctx, api, p, mk, id, data := m.ctx, m.api, c.peer, m.mk(), l.id, k.Data
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(ctx, pressWait)
			defer cancel()
			ans, err := api.MessagesGetBotCallbackAnswer(ctx, &tg.MessagesGetBotCallbackAnswerRequest{Peer: p, MsgID: id, Data: data})
			return pressedMsg{mk, ans, err}
		}
	case *tg.InlineButtonTypeURL:
		return openWeb(k.URL)
	case *tg.InlineButtonTypeURLAuth: // opened without logging in through Telegram
		return openWeb(k.URL)
	case *tg.InlineButtonTypeCopy:
		return copyCmd(k.CopyText, "nội dung nút")
	}
	return m.toastCmd(needsApp)
}

const pressNote = "Đang chờ bot trả lời…"

// openWeb opens an http(s) address a bot gave; anything else is only shown.
func openWeb(addr string) tea.Cmd {
	if u, ok := webURL(addr); ok {
		return openLinkCmd(u)
	}
	return func() tea.Msg { return toastMsg{"không mở được địa chỉ này: " + addr} }
}

// onPressed shows what the bot answered: a short notice, an alert (a box that stays until closed), or an
// address to open. Most bots answer nothing and change the message instead (that comes as an edit).
func (m *model) onPressed(r pressedMsg) tea.Cmd {
	m.pressing = false
	if m.note == pressNote {
		m.note = ""
	}
	if m.cur == "" { // the chat was closed meanwhile: what its bot says stays off the screen
		return nil
	}
	switch {
	case tgerr.Is(r.err, errBotTimeout):
		m.err = "bot không trả lời"
		return nil
	case r.err != nil:
		m.err = "bấm nút lỗi: " + errText(r.err)
		return nil
	case r.ans == nil:
		return nil
	}
	var cmds []tea.Cmd
	if r.ans.URL != "" {
		cmds = append(cmds, openWeb(r.ans.URL))
	}
	if text := clean(r.ans.Message); text != "" {
		if r.ans.Alert && r.mk == m.mk() && m.menu == nil {
			m.menu = &ctxMenu{x: m.side + 1 + gutter + 2, y: m.msgY() + 1, title: "Bot trả lời · bấm để chép", icons: m.cfg.icons,
				items: origRows(text, func(*model) tea.Cmd { return copyCmd(text, "câu trả lời của bot") })}
			m.placeMenu()
		} else {
			cmds = append(cmds, m.toastCmd(text))
		}
	}
	return tea.Batch(cmds...)
}

// botItem is the message menu's way to the buttons under a message, for those who do not use the mouse.
func (m *model) botItem(l line) *menuItem {
	if !hasInline(&l) {
		return nil
	}
	return &menuItem{icon: icOpen, label: "Nút của bot", hint: "›", run: func(m *model) tea.Cmd {
		rows, _ := botRows(l.msg)
		var it []menuItem
		n := 0
		for _, row := range rows {
			for _, b := range row {
				addr := strconv.Itoa(l.id) + ":" + strconv.Itoa(n)
				it = append(it, menuItem{label: b.label, run: func(m *model) tea.Cmd { return m.pressBot(addr) }})
				n++
			}
		}
		m.subMenu("Nút của bot", it)
		return nil
	}}
}

// --- commands -----------------------------------------------------------------------

// botCmd is one command of a bot: "/start", or "/start@name_bot" in a group.
type botCmd struct{ cmd, desc string }

// cmdsMsg answers the one request for the commands of the bots in chat key.
type cmdsMsg struct {
	key  string
	cmds []botCmd
	err  error
}

// commandsOf turns what Telegram says about the bots of a chat into their commands; names (user id →
// username) is given for a group, where a command carries its bot.
func commandsOf(infos []tg.BotInfo, names map[int64]string) []botCmd {
	var out []botCmd
	for _, bi := range infos {
		for _, c := range bi.Commands {
			cmd := "/" + flat(clean(c.Command))
			if name := names[bi.UserID]; name != "" {
				cmd += "@" + name
			}
			out = append(out, botCmd{cmd, flat(clean(c.Description))})
		}
	}
	return out
}

func usernames(us []tg.UserClass) map[int64]string {
	out := map[int64]string{}
	for _, u := range us {
		if v, ok := u.(*tg.User); ok && v.Username != "" {
			out[v.ID] = v.Username
		}
	}
	return out
}

// loadCommands asks once for the commands of the bot in a private chat, or of the bots of a group.
func loadCommands(ctx context.Context, api *tg.Client, p tg.InputPeerClass) ([]botCmd, error) {
	switch v := p.(type) {
	case *tg.InputPeerUser:
		full, err := api.UsersGetFullUser(ctx, &tg.InputUser{UserID: v.UserID, AccessHash: v.AccessHash})
		if err != nil {
			return nil, err
		}
		if bi, ok := full.FullUser.GetBotInfo(); ok {
			return commandsOf([]tg.BotInfo{bi}, nil), nil
		}
	case *tg.InputPeerChat:
		full, err := api.MessagesGetFullChat(ctx, v.ChatID)
		if err != nil {
			return nil, err
		}
		if cf, ok := full.FullChat.(*tg.ChatFull); ok {
			return commandsOf(cf.BotInfo, usernames(full.Users)), nil
		}
	case *tg.InputPeerChannel:
		full, err := api.ChannelsGetFullChannel(ctx, &tg.InputChannel{ChannelID: v.ChannelID, AccessHash: v.AccessHash})
		if err != nil {
			return nil, err
		}
		if cf, ok := full.FullChat.(*tg.ChannelFull); ok {
			return commandsOf(cf.BotInfo, usernames(full.Users)), nil
		}
	}
	return nil, nil
}

// cmdToken is the command being typed: the box starts with "/" and the cursor is still in that first word.
func cmdToken(val string, pos int) (q string, ok bool) {
	rs := []rune(val)
	pos = min(pos, len(rs))
	if pos < 1 || rs[0] != '/' {
		return "", false
	}
	for _, r := range rs[:pos] {
		if unicode.IsSpace(r) {
			return "", false
		}
	}
	return string(rs[1:pos]), true
}

func filterCmds(all []botCmd, q string) []botCmd {
	q = fold(q)
	var out []botCmd
	for _, c := range all {
		if strings.HasPrefix(fold(c.cmd[1:]), q) {
			out = append(out, c)
		}
	}
	return out
}

func (m *model) setCmds(cs []botCmd) {
	m.cc, m.csel = cs, 0
}

// cmdCheck runs after the input changed: suggests the bot's commands while a "/word" is being typed. The
// commands of a chat are asked for once, the first time.
func (m *model) cmdCheck() tea.Cmd {
	c := m.curChat()
	q, ok := "", len(m.in.val) > 0 && m.in.val[0] == '/' // looked at first: a long draft is not copied on every key
	if ok {
		q, ok = cmdToken(m.in.Value(), m.in.Position())
	}
	if !ok || c == nil || m.api == nil || m.edit != nil || c.broadcast || (c.key[0] == 'u' && !c.bot) {
		if len(m.cc) > 0 {
			m.setCmds(nil)
		}
		return nil
	}
	if all, asked := m.cmds[c.key]; asked {
		if cs := filterCmds(all, q); len(cs) > 0 || len(m.cc) > 0 {
			m.setCmds(cs)
		}
		return nil
	}
	if m.cmds == nil {
		m.cmds = map[string][]botCmd{}
	}
	// shortcut: asked once per chat and run; a failed request is not tried again until the app restarts
	m.cmds[c.key] = nil
	ctx, api, p, key := m.ctx, m.api, c.peer, c.key
	return func() tea.Msg {
		cs, err := loadCommands(ctx, api, p)
		return cmdsMsg{key, cs, err}
	}
}

func (m *model) onCmds(r cmdsMsg) tea.Cmd {
	if r.err != nil {
		return m.toastCmd("không xem được lệnh của bot: " + errText(r.err))
	}
	m.cmds[r.key] = r.cmds
	if c := m.curChat(); c != nil && c.key == r.key {
		return m.cmdCheck()
	}
	return nil
}

// cmdKey handles the keys of the open suggestions. Enter on a command already typed in full is not taken:
// it sends, as it would without the bar.
func (m *model) cmdKey(s string) bool {
	switch s {
	case "up":
		m.csel = (m.csel + len(m.cc) - 1) % len(m.cc)
	case "down":
		m.csel = (m.csel + 1) % len(m.cc)
	case "tab", "enter":
		if s == "enter" && m.cmdWhole() {
			m.setCmds(nil)
			return false
		}
		m.takeCmd(m.cc[m.csel])
		return true
	case "esc":
		m.setCmds(nil)
		return true
	default:
		return false
	}
	return true
}

// cmdWhole says that the chosen command is typed in full already.
func (m *model) cmdWhole() bool {
	q, _ := cmdToken(m.in.Value(), m.in.Position())
	return len(m.cc) > 0 && "/"+q == m.cc[m.csel].cmd
}

// takeCmd replaces the "/word" before the cursor by the command.
func (m *model) takeCmd(c botCmd) {
	rs := []rune(m.in.Value())
	pos := min(m.in.Position(), len(rs))
	out := c.cmd + " "
	m.in.SetValue(out + strings.TrimLeft(string(rs[pos:]), " "))
	m.in.SetCursor(len([]rune(out)))
	m.setCmds(nil)
}
