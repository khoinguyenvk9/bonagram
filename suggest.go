package main

// The list of suggestions right above the message box: members after "@", a bot's commands after "/", emoji after
// ":". It is drawn over the messages (overlayPicks), so nothing moves when it opens. The keys are handled where
// each kind lives (mentionKey, cmdKey, emojiKey); the mouse here.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const (
	pickRows = 6 // suggestions shown at once
	pickPad  = 2 // blank cells left and right
)

// picks is what is suggested now: how many, the chosen one and what was typed. None while the keys are for
// something else (a selected message, a search).
func (m *model) picks() (n int, sel *int, q string) {
	switch {
	case !m.in.Focused() || m.browse || m.searching || m.ms != nil || m.prompt != "":
		return 0, nil, ""
	case len(m.mc) > 0:
		return len(m.mc), &m.msel, m.mq
	case len(m.ec) > 0:
		_, q, _ = emojiToken(m.in.Value(), m.in.Position())
		return len(m.ec), &m.esel, q
	case len(m.cc) > 0:
		q, _ = cmdToken(m.in.Value(), m.in.Position())
		return len(m.cc), &m.csel, q
	}
	return 0, nil, ""
}

// pickText is suggestion i: what it is and, muted at the end of its row, what goes with it.
func (m *model) pickText(i int) (left, right string) {
	switch {
	case len(m.mc) > 0:
		if u := m.mc[i]; u.username != "" {
			return u.name, "@" + u.username
		}
		return m.mc[i].name, ""
	case len(m.ec) > 0:
		return m.ec[i].e + "  " + strings.Fields(m.ec[i].words)[0], ""
	}
	return m.cc[i].cmd, m.cc[i].desc
}

// takePick writes the chosen suggestion into the box.
func (m *model) takePick() {
	switch {
	case len(m.mc) > 0:
		m.pickMention(m.mc[m.msel])
	case len(m.ec) > 0:
		m.takeEmoji(m.ec[m.esel])
	case len(m.cc) > 0:
		m.takeCmd(m.cc[m.csel])
	}
}

// pickBox is where the list is: over the last rows above the message box, as wide as that.
func (m *model) pickBox(n int) (x, y, w, rows int) {
	bottom := m.h - 3 - m.in.Height() // the top border of the box; the keys bar is under it
	rows = max(min(n, pickRows, bottom-m.msgY()), 0)
	return m.side + 3, bottom - rows, max(m.vp.Width-4, 1), rows
}

// fixPicks keeps the choice among the rows shown.
func (m *model) fixPicks() {
	n, sel, _ := m.picks()
	if n == 0 {
		m.pickTop = 0
		return
	}
	_, _, _, rows := m.pickBox(n)
	m.pickTop = max(min(m.pickTop, *sel, n-rows), *sel-rows+1, 0)
}

func (m *model) overlayPicks(rows []string) {
	n, sel, q := m.picks()
	if n == 0 {
		return
	}
	x, y, w, shown := m.pickBox(n)
	box, inner := make([]string, 0, shown), max(w-2*pickPad, 1)
	for i := m.pickTop; i < min(m.pickTop+shown, n); i++ {
		left, right := m.pickText(i)
		right = cut(right, inner/2)
		rw := ansi.StringWidth(right)
		left = cut(left, max(inner-rw-1, 1))
		bg, draw := cBoost, ink
		if i == *sel {
			bg, draw = cKey, inkB
		}
		gap := strings.Repeat(" ", max(inner-rw-ansi.StringWidth(left), 0))
		if at := matchAt(left, q); at[0] >= 0 { // what was typed, in the name
			rs := []rune(left)
			left = draw(cFg, string(rs[:at[0]])) + draw(cAccent, string(rs[at[0]:at[1]])) + draw(cFg, string(rs[at[1]:]))
		} else {
			left = draw(cFg, left)
		}
		box = append(box, paint(strings.Repeat(" ", pickPad)+left+gap+ink(cMuted, right), w, cFg, bg))
	}
	overlayAt(rows, x, y, box, w)
}

// pickMouse handles the mouse over the list: the row under it is the choice, a click writes it, the wheel moves
// it. done=false: the mouse is somewhere else.
func (m *model) pickMouse(e tea.MouseMsg) (done bool) {
	n, sel, _ := m.picks()
	if n == 0 {
		return false
	}
	x, y, w, rows := m.pickBox(n)
	if e.X < x || e.X >= x+w || e.Y < y || e.Y >= y+rows {
		return false
	}
	switch at := min(m.pickTop+e.Y-y, n-1); {
	case e.Button == tea.MouseButtonWheelUp:
		*sel = max(*sel-1, 0)
	case e.Button == tea.MouseButtonWheelDown:
		*sel = min(*sel+1, n-1)
	case e.Action == tea.MouseActionMotion:
		*sel = at
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft:
		*sel = at
		m.takePick()
	}
	return true
}
