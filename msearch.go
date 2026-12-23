package main

// Searching the text of the messages of the open chat (Ctrl+F): the server finds them, the results replace the
// message view as a list, and Enter on one loads the messages around it and highlights it.

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

const (
	searchLimit  = 50 // results asked for; no paging
	aroundBefore = 20 // messages loaded around a result: this many newer ...
	aroundTotal  = 40 // ... and this many in all
)

type msearch struct {
	q    textinput.Model // its own field in the header, so the message box keeps its draft
	ran  string          // the query the results are for
	res  []line          // newest first
	hit  [][2]int        // per result: the match in flat(text), in runes; -1 when not found
	sel  int
	busy bool
	seq  int
}

type (
	searchMsg struct {
		seq   int
		q     string
		lines []line
		err   error
	}
	aroundMsg struct {
		mk, key string
		id      int
		lines   []line
		err     error
		jump    bool // asked by a click on the pinned row or a reply quote, not by the search
	}
)

// searchChat asks the server for the messages of a chat (of one forum topic when topic > 0) that contain q.
func searchChat(ctx context.Context, api *tg.Client, p tg.InputPeerClass, topic int, q string) ([]line, error) {
	req := &tg.MessagesSearchRequest{Peer: p, Q: q, Filter: &tg.InputMessagesFilterEmpty{}, Limit: searchLimit}
	if topic > 0 {
		req.TopMsgID = topic
	}
	res, err := api.MessagesSearch(ctx, req)
	if err != nil {
		return nil, err
	}
	var out []line
	for _, l := range linesOf(res) {
		if !l.event {
			out = append(out, l)
		}
	}
	return out, nil
}

// loadAround reads the messages around message id, oldest first.
func loadAround(ctx context.Context, api *tg.Client, p tg.InputPeerClass, topic, id int) ([]line, error) {
	var res tg.MessagesMessagesClass
	var err error
	if topic > 0 {
		res, err = api.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{Peer: p, MsgID: topic, OffsetID: id, AddOffset: -aroundBefore, Limit: aroundTotal})
	} else {
		res, err = api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: p, OffsetID: id, AddOffset: -aroundBefore, Limit: aroundTotal})
	}
	if err != nil {
		return nil, err
	}
	ls := linesOf(res)
	sort.Slice(ls, func(i, j int) bool { return ls[i].id < ls[j].id })
	fillQuotes(ctx, api, p, ls)
	return ls, nil
}

func (m *model) startMsgSearch() {
	c := m.curChat()
	if c == nil || m.api == nil {
		return
	}
	q := textinput.New()
	q.Cursor.SetMode(cursor.CursorHide) // the real cursor shows where typing goes, see setCursor
	q.Prompt, q.Placeholder = " ", "Tìm trong "+c.title+"…"
	q.PlaceholderStyle, q.TextStyle = fg(cMuted), fg(cFg)
	q.Focus()
	m.ms = &msearch{q: q}
	m.browse, m.searching = false, false
	m.in.Blur()
	m.layout()
	m.render()
}

func (m *model) stopMsgSearch() {
	if m.ms == nil {
		return
	}
	m.ms = nil
	m.in.Focus()
	m.layout()
	m.render()
}

// msStatus is the end of the search field: how the search went.
func (s *msearch) status() string {
	switch {
	case s.busy:
		return "đang tìm…"
	case len(s.res) > 0:
		return strconv.Itoa(len(s.res)) + " kết quả"
	case s.ran != "":
		return "không thấy"
	}
	return "Enter để tìm"
}

// matchAt finds q in s ignoring case and accents (like the chat search) and returns where, in runes of s.
func matchAt(s, q string) [2]int {
	fq := fold(q)
	if fq == "" {
		return [2]int{-1, -1}
	}
	rs := []rune(s)
	var f strings.Builder
	var at []int // rune of s behind each rune of f; folding a rune gives one rune or none (a combining mark)
	for i, r := range rs {
		for _, x := range fold(string(r)) {
			f.WriteRune(x)
			at = append(at, i)
		}
	}
	j := strings.Index(f.String(), fq)
	if j < 0 {
		return [2]int{-1, -1}
	}
	k := utf8.RuneCountInString(f.String()[:j])
	end := at[k+utf8.RuneCountInString(fq)-1] + 1
	for end < len(rs) && fold(string(rs[end])) == "" { // keep the marks of the last letter
		end++
	}
	return [2]int{at[k], end}
}

func (m *model) msKey(k tea.KeyMsg) tea.Cmd {
	s, c := m.ms, m.curChat()
	switch k.String() {
	case "esc":
		m.stopMsgSearch()
		return nil
	case "up", "down":
		if len(s.res) > 0 {
			s.sel = max(0, min(s.sel+map[string]int{"up": -1, "down": 1}[k.String()], len(s.res)-1))
			m.render()
		}
		return nil
	case "enter":
		q := strings.TrimSpace(s.q.Value())
		if c == nil {
			return nil
		}
		if q == s.ran && len(s.res) > 0 {
			l := s.res[s.sel]
			ctx, api, p, mk, key, tp := m.ctx, m.api, c.peer, m.mk(), c.key, 0
			if c.forum {
				tp = c.topic
			}
			jr, self := m.jr, m.selfKey
			return func() tea.Msg {
				ls, err := loadAround(ctx, api, p, tp, l.id)
				ls = jr.around(key, self, tp, ls)
				return aroundMsg{mk: mk, key: key, id: l.id, lines: ls, err: err}
			}
		}
		if q == "" {
			return nil
		}
		s.seq++
		s.busy, s.res = true, nil
		m.layout()
		m.render()
		ctx, api, p, seq, tp := m.ctx, m.api, c.peer, s.seq, 0
		if c.forum {
			tp = c.topic
		}
		return func() tea.Msg {
			ls, err := searchChat(ctx, api, p, tp, q)
			return searchMsg{seq, q, ls, err}
		}
	case "pgup", "pgdown", "ctrl+b", "ctrl+o", "ctrl+r":
		return nil
	}
	var cmd tea.Cmd
	s.q, cmd = s.q.Update(k)
	return cmd
}

func (m *model) onSearchResult(r searchMsg) {
	s := m.ms
	if s == nil || r.seq != s.seq {
		return
	}
	s.busy, s.ran, s.res, s.sel = false, r.q, r.lines, 0
	s.hit = make([][2]int, len(r.lines)) // once here, not per redraw: folding is per rune
	for i, l := range r.lines {
		s.hit[i] = matchAt(flat(l.text), r.q)
	}
	if r.err != nil {
		m.err = "tìm tin lỗi: " + errText(r.err)
	}
	m.layout()
	m.render()
	m.vp.GotoTop()
}

// onAround shows the messages around a search result and highlights it. The view then holds an old stretch, not
// the end of the chat: new messages are not added to it until Esc goes back to the latest.
func (m *model) onAround(a aroundMsg) tea.Cmd {
	if a.err != nil {
		m.err = "mở tin lỗi: " + errText(a.err)
		if a.key == m.opening { // the empty view now says it failed
			m.opening = ""
			m.render()
		}
		return nil
	}
	i := indexOfID(a.lines, a.id)
	if a.jump && i < 0 && a.mk == m.mk() {
		cmd := m.toastCmd("Không tìm thấy tin gốc, có thể đã bị xoá")
		if _, ok := m.msgs[a.mk]; !ok { // opened for that message: show the chat all the same
			cmd = tea.Batch(cmd, m.loadCmd(*m.curChat(), a.mk))
		}
		return cmd
	}
	if i < 0 || (m.ms == nil && !a.jump) || a.mk != m.mk() {
		return nil
	}
	m.stopMsgSearch()
	m.msgs[a.mk], m.more[a.mk], m.detached[a.mk] = append(a.lines, notSent(m.msgs[a.mk])...), true, true
	m.bsel, m.browse, m.opening = i, true, ""
	m.in.Blur()
	m.layout()
	m.render()
	m.reveal()
	return m.thumbCmds()
}

// backToLatest leaves an old stretch of the chat (after a search) and reloads the newest messages.
func (m *model) backToLatest() tea.Cmd {
	mk, c := m.mk(), m.curChat()
	if c == nil || !m.detached[mk] {
		return nil
	}
	delete(m.detached, mk)
	m.layout()
	return m.loadCmd(*c, mk)
}

// excerpt splits text around the match h (from matchAt) and keeps the match in view: what comes before it starts
// up to lead runes earlier, at a word. Without a match all of text is before.
func excerpt(text string, h [2]int, lead int) (before, match, after string) {
	if h[0] < 0 {
		return text, "", ""
	}
	rs, from, dots := []rune(text), 0, ""
	if h[0] > lead {
		from, dots = h[0]-lead, "…"
		for j := from; j < h[0]; j++ {
			if rs[j] == ' ' {
				from = j + 1
				break
			}
		}
	}
	return dots + string(rs[from:h[0]]), string(rs[h[0]:h[1]]), string(rs[h[1]:])
}

// renderResults draws the search results in place of the messages.
func (m *model) renderResults() {
	s := m.ms
	m.lineAt, m.hits, m.links, m.nLines, m.quoteAt = m.lineAt[:0], m.hits[:0], m.links[:0], len(s.res), m.quoteAt[:0]
	rows := make([]string, len(s.res))
	for i, l := range s.res {
		text := flat(l.text)
		if h := s.hit[i]; h[0] >= 0 {
			before, match, after := excerpt(text, h, 20)
			text = before + inkB(cAccent, match) + after
		}
		bar, head := " ", fg(cMuted).Render(l.at.Format("02/01 15:04"))+"  "+nameStyle(l.from).Render(l.from)+": "
		row := ansi.Truncate(bar+" "+head+text, max(m.vp.Width-1, 1), "…")
		if i == s.sel {
			row = paint("▌ "+ansi.Truncate(head+text, max(m.vp.Width-3, 1), "…"), m.vp.Width, cFg, cSel)
		}
		rows[i] = row
	}
	m.rows, m.rowSel = rows, make([]cols, len(rows))
	for i := range m.rowSel { // a result is one row: all of it can be marked
		m.rowSel[i] = cols{gutter, m.vp.Width}
	}
	m.setContent(rows)
	switch {
	case s.sel < m.vp.YOffset:
		m.vp.SetYOffset(s.sel)
	case s.sel >= m.vp.YOffset+m.vp.Height:
		m.vp.SetYOffset(s.sel - m.vp.Height + 1)
	}
}
