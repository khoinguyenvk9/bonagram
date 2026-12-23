package main

// The forward popup: F (or the menu's Chuyển tiếp) opens a box over the messages with a search field and the
// chats. A click or Enter only marks a chat (✓, named on the send row); Enter on the marked chat or a click
// on the send row forwards. Before it, one click in the chat list sent at once, and messages went to the
// wrong person.

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type fwdPick struct {
	ids      []int // the messages to forward, oldest first
	q        textinput.Model
	sel, top int  // highlighted row of the list, first row shown
	to       chat // the marked target; to.key == "": none yet
}

const (
	fwdChrome  = 7 // rows around the list: blank, title, search, line | line, send row, blank
	fwdListTop = 4 // first list row inside the box
	fwdRowsMax = 10
	fwdWMax    = 52
)

func (m *model) startForward(ls ...line) {
	q := textinput.New()
	q.Cursor.SetMode(cursor.CursorHide) // the real cursor shows where typing goes (setCursor)
	q.Prompt = " "
	q.Placeholder = "Tìm chat…"
	q.PlaceholderStyle = fg(cMuted)
	q.TextStyle = fg(cFg)
	q.Focus()
	m.fw = &fwdPick{q: q}
	for _, l := range ls {
		m.fw.ids = append(m.fw.ids, l.id)
	}
	m.found = nil
	m.fseq++
	m.in.Blur()
}

// closeForward drops the popup and gives the cursor back to the message box, or to the messages still marked.
func (m *model) closeForward() {
	m.fw, m.found, m.browse = nil, nil, len(m.marked) > 0
	m.fseq++
	if !m.browse {
		m.in.Focus()
	}
	m.render()
}

// fwdList is the popup's chats: every chat (not only the open folder's), or the matches and people found.
func (m *model) fwdList() []int { return m.visibleFor(m.fw.q.Value(), nil) }

// fwdBox is where the popup sits: centred over the message view, the list as tall as the window allows.
func (m *model) fwdBox() (x, y, w, rows int) {
	w = max(min(fwdWMax, m.w-2), 10)
	rows = max(1, min(fwdRowsMax, m.h-1-fwdChrome-2))
	x = max(0, min(m.side+1+(m.vp.Width-w)/2, m.w-w))
	y = max(0, (m.h-1-fwdChrome-rows)/2)
	return
}

// fwdFix keeps the highlighted row inside the list and in view.
func (m *model) fwdFix(n int) {
	fw := m.fw
	_, _, _, rows := m.fwdBox()
	fw.sel = max(0, min(fw.sel, n-1))
	fw.top = max(0, min(fw.top, fw.sel), fw.sel-rows+1)
}

// fwdEnter marks the highlighted chat, or forwards when it is the marked one already.
func (m *model) fwdEnter(vis []int) tea.Cmd {
	fw := m.fw
	if fw.sel < len(vis) && m.chatAt(vis[fw.sel]).key != fw.to.key {
		fw.to = m.chatAt(vis[fw.sel])
		return nil
	}
	if fw.to.key != "" {
		return m.forwardTo()
	}
	return nil
}

func (m *model) fwdKey(k tea.KeyMsg) tea.Cmd {
	fw, vis := m.fw, m.fwdList()
	switch k.String() {
	case "esc":
		m.closeForward()
		return nil
	case "up":
		fw.sel--
	case "down":
		fw.sel++
	case "enter":
		return m.fwdEnter(vis)
	default:
		before := fw.q.Value()
		var c tea.Cmd
		fw.q, c = fw.q.Update(k)
		if fw.q.Value() != before {
			fw.sel, fw.top = 0, 0
			return tea.Batch(c, m.peopleCheck())
		}
		return c
	}
	m.fwdFix(len(vis))
	return nil
}

// fwdMouse: hovering highlights a chat, a click marks it, a click on the send row forwards, the wheel
// scrolls, a click outside the box closes it.
func (m *model) fwdMouse(e tea.MouseMsg) tea.Cmd {
	fw, vis := m.fw, m.fwdList()
	x, y, w, rows := m.fwdBox()
	in := e.X >= x && e.X < x+w && e.Y >= y && e.Y < y+fwdChrome+rows
	r := e.Y - y - fwdListTop
	onList := in && r >= 0 && r < rows && fw.top+r < len(vis)
	switch {
	case e.Button == tea.MouseButtonWheelUp:
		fw.sel--
	case e.Button == tea.MouseButtonWheelDown:
		fw.sel++
	case e.Action == tea.MouseActionMotion:
		if onList {
			fw.sel = fw.top + r
		}
	case e.Action != tea.MouseActionPress || e.Button != tea.MouseButtonLeft:
	case onList:
		fw.sel = fw.top + r
		fw.to = m.chatAt(vis[fw.sel])
	case in && e.Y == y+fwdChrome+rows-2:
		if fw.to.key != "" {
			return m.forwardTo()
		}
	case !in:
		m.closeForward()
		return nil
	}
	m.fwdFix(len(vis))
	return nil
}

// forwardTo sends the popup's message to the marked chat (a person found on the server joins the list).
func (m *model) forwardTo() tea.Cmd {
	fw, from := m.fw, m.curChat()
	i := m.index(fw.to.key)
	if i < 0 {
		m.found = []chat{fw.to}
		i = m.pick(len(m.chats))
	}
	m.marked = nil
	m.closeForward()
	if from == nil || i < 0 {
		return nil
	}
	ids, to, src, ctx, api := fw.ids, m.chats[i], from.peer, m.ctx, m.api
	do := m.act("forward", "", 0, countOf(ids)+"tới "+to.title, func() error { return forwardMsg(ctx, api, src, to.peer, ids) })
	return func() tea.Msg {
		a := do().(actMsg)
		a.key = to.key
		return a
	}
}

// countOf is "3 tin " for several messages, nothing for one.
func countOf(ids []int) string {
	if len(ids) < 2 {
		return ""
	}
	return strconv.Itoa(len(ids)) + " tin "
}

// overlayForward draws the popup over the finished frame rows, like the right-click menu (no border, the
// lighter background), and puts the real cursor in its search field.
func (m *model) overlayForward(rows []string) {
	fw, vis := m.fw, m.fwdList()
	x, y, w, n := m.fwdBox()
	pad, inner := strings.Repeat(" ", menuPad), w-2*menuPad
	fw.q.Width = max(inner-3, 1)
	blank := paint("", w, cFg, cBoost)
	line := paint(pad+ink(cDivider, strings.Repeat("─", inner)), w, cFg, cBoost)
	box := []string{
		blank,
		paint(pad+inkB(cMuted, "Chuyển tiếp "+countOf(fw.ids)+"tới…"), w, cFg, cBoost),
		paint(pad+paint(" "+fw.q.View(), inner, cFg, cBg), w, cFg, cBoost),
		line,
	}
	for r := 0; r < n; r++ {
		p := fw.top + r
		if p >= len(vis) {
			txt := ""
			if p == 0 {
				txt = ink(cMuted, "Không có chat nào khớp")
			}
			box = append(box, paint(pad+txt, w, cFg, cBoost))
			continue
		}
		c := m.chatAt(vis[p])
		bg, mark := cBoost, "  "
		if p == fw.sel {
			bg = cKey
		}
		if c.key == fw.to.key {
			mark = ink(cAccent, "✓ ")
		}
		box = append(box, paint(pad+mark+cut(c.title, inner-2), w, cFg, bg))
	}
	send, bg := ink(cMuted, "Chọn một chat để gửi tới"), cBoost
	if fw.to.key != "" {
		hint := ""
		if fw.sel < len(vis) && m.chatAt(vis[fw.sel]).key == fw.to.key {
			hint = keyCap("enter")
		}
		hw := ansi.StringWidth(hint)
		send, bg = fit(inkB(cAccent, cut("Gửi tới "+fw.to.title, inner-hw-1)), inner-hw)+hint, cWarm
	}
	box = append(box, line, paint(pad+send, w, cFg, bg), blank)
	overlayAt(rows, x, y, box, w)
	setCursor(y+2, x+menuPad+2+textWidth(fw.q.Value(), fw.q.Position(), fw.q.Width))
}
