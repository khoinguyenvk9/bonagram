package main

// Selecting several messages in browse mode: the space bar, or "Chọn" in the message menu, marks one. While any
// is marked F, C, D and the right-click menu act on all of them, a click marks or unmarks, and Esc drops the marks.

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const markMax = 100 // Telegram takes at most this many messages in one forward or delete

// canMark: only what Telegram still has can be forwarded or deleted.
func canMark(l line) bool { return l.id != 0 && !l.event && !l.gone }

// markedLines are the marked messages of the open view, oldest first.
func (m *model) markedLines() []line {
	if len(m.marked) == 0 {
		return nil
	}
	var out []line
	for _, l := range m.lines() {
		if m.marked[l.id] && canMark(l) {
			out = append(out, l)
		}
	}
	return out
}

func (m *model) toggleMark(l line) tea.Cmd {
	switch {
	case !canMark(l):
		return m.toastCmd("Không chọn được tin này")
	case m.marked[l.id]:
		delete(m.marked, l.id)
	case len(m.marked) >= markMax:
		return m.toastCmd(fmt.Sprintf("Chỉ chọn được tối đa %d tin", markMax))
	case m.marked == nil:
		m.marked = map[int]bool{l.id: true}
	default:
		m.marked[l.id] = true
	}
	m.render()
	return nil
}

func (m *model) dropMarks() {
	m.marked = nil
	m.render()
}

// clickMark is a click on a message while others are marked: nothing opens, it only marks or unmarks.
func (m *model) clickMark(y int) tea.Cmd {
	i, ok := m.msgIndexAt(y)
	if !ok {
		return nil
	}
	m.dropQuestion()
	m.bsel = i
	return m.toggleMark(m.lines()[i])
}

// markKey handles the browse-mode keys that act on every marked message; false when none is marked.
func (m *model) markKey(s string) (tea.Cmd, bool) {
	ls := m.markedLines()
	if len(ls) == 0 || m.api == nil {
		return nil, false
	}
	switch s {
	case "esc":
		m.dropMarks()
	case "f":
		m.startForward(ls...)
	case "c":
		m.dropMarks()
		return copyLines(ls), true
	case "d":
		own := m.ownIDs(ls)
		if len(own) == 0 {
			return m.toastCmd("Chỉ xoá được tin của bạn"), true
		}
		kept := ""
		if n := len(ls) - len(own); n > 0 {
			kept = fmt.Sprintf(" (giữ lại %d tin của người khác)", n)
		}
		m.del = own
		m.setPrompt(fmt.Sprintf("Xoá %d tin của bạn với mọi người%s? y = xoá · phím khác = giữ", len(own), kept))
	default:
		return nil, false
	}
	return nil, true
}

// ownIDs are the messages of ls that may be deleted: never those of others (it would remove them for everybody).
func (m *model) ownIDs(ls []line) []int {
	c := m.curChat()
	if c == nil {
		return nil
	}
	var ids []int
	for _, l := range ls {
		if m.mine(l, c) {
			ids = append(ids, l.id)
		}
	}
	return ids
}

// copyLines copies messages as they were written, one after the other; who wrote each when there are several people.
func copyLines(ls []line) tea.Cmd {
	several := slices.ContainsFunc(ls, func(l line) bool { return l.from != ls[0].from })
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.text // "[ảnh]" for a photo without a caption
		if l.msg != nil && l.msg.Message != "" {
			out[i] = l.msg.Message
		}
		if several {
			out[i] = l.from + ": " + out[i]
		}
	}
	return copyCmd(strings.Join(out, "\n"), fmt.Sprintf("%d tin", len(ls)))
}

// markedMenu is the right-click menu while messages are marked.
func (m *model) markedMenu(ls []line) []menuItem {
	key := func(s string) func(*model) tea.Cmd {
		return func(m *model) tea.Cmd { cmd, _ := m.markKey(s); return cmd }
	}
	it := []menuItem{
		{icon: icForward, label: fmt.Sprintf("Chuyển tiếp %d tin", len(ls)), hint: "F", run: key("f")},
		{icon: icCopy, label: fmt.Sprintf("Chép %d tin", len(ls)), hint: "C", run: key("c")},
	}
	if own := m.ownIDs(ls); len(own) > 0 {
		it = append(it, menuItem{icon: icTrash, label: fmt.Sprintf("Xoá %d tin của bạn", len(own)), hint: "D  ›", danger: true, run: func(m *model) tea.Cmd {
			return m.confirmDelete(fmt.Sprintf("Xoá %d tin của bạn?", len(own)), own)
		}})
	}
	return append(it, menuSep, menuItem{icon: icCancel, label: "Bỏ chọn", hint: "Esc", run: key("esc")})
}
