package main

// Polls: the options under the question, a click votes. The results come with our own vote (its answer) and
// from the votes of others (updateMessagePoll).

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

// pollURL starts the address of an option in m.links: "poll:<message id>:<n>", like a bot's button (botURL).
const pollURL = "poll:"

const pctW = 6 // cells of "  100%"

type pollOpt struct {
	text            string
	option          []byte // what a vote sends
	voters          int
	chosen, correct bool
}

type (
	pollMsg struct { // the votes of poll id changed
		id   int64
		poll *tg.Poll // the poll itself when the update carries it (it was closed)
		res  tg.PollResults
	}
	votedMsg struct { // the answer to our vote
		polls []pollMsg
		err   error
	}
)

// pollOf is the poll drawn under l, nil when it has none.
func pollOf(l *line) *tg.MessageMediaPoll {
	if l == nil || l.gone || l.msg == nil {
		return nil
	}
	p, _ := l.msg.Media.(*tg.MessageMediaPoll)
	return p
}

// pollOpts joins the options with their results; voted says that one of them is ours.
func pollOpts(p *tg.MessageMediaPoll) (opts []pollOpt, voted bool) {
	for _, a := range p.Poll.Answers {
		v, ok := a.(*tg.PollAnswer)
		if !ok {
			continue
		}
		o := pollOpt{text: flat(clean(v.Text.Text)), option: v.Option}
		for _, r := range p.Results.Results {
			if bytes.Equal(r.Option, v.Option) {
				o.voters, o.chosen, o.correct = r.Voters, r.Chosen, r.Correct
			}
		}
		voted = voted || o.chosen
		opts = append(opts, o)
	}
	return opts, voted
}

// optMark is the sign before an option: a circle for one choice, a square for several; in an answered quiz
// what was right and what was wrong.
func optMark(p *tg.Poll, o pollOpt, results bool) (mark, colour string) {
	switch {
	case p.Quiz && results && o.correct:
		return "✓", cGood
	case p.Quiz && results && o.chosen:
		return "✗", cErr
	case p.MultipleChoice && o.chosen:
		return "■", cAccent
	case p.MultipleChoice:
		return "□", cMuted
	case o.chosen:
		return "●", cAccent
	}
	return "○", cMuted
}

func pollFoot(p *tg.MessageMediaPoll) string {
	s := strconv.Itoa(p.Results.TotalVoters) + " phiếu"
	if p.Poll.PublicVoters { // said before voting: the others see who chose what
		s += " · công khai"
	} else {
		s += " · ẩn danh"
	}
	if p.Poll.Quiz {
		s += " · câu đố"
	}
	if p.Poll.MultipleChoice {
		s += " · chọn nhiều"
	}
	if p.Poll.Closed {
		return s + " · đã đóng"
	}
	return s + " · bấm để chọn"
}

// drawPoll draws the options as a card at most w cells wide and the line under them. Like drawBotRows: the spans
// carry addr plus the option's number. The percentages show once we voted or the poll is closed, as in Telegram.
func drawPoll(p *tg.MessageMediaPoll, w int, addr, hover string) (out []string, spans []linkSpan) {
	opts, voted := pollOpts(p)
	results := len(p.Results.Results) > 0 && (voted || p.Poll.Closed)
	texts, tw := make([][]string, len(opts)), 0
	for i, o := range opts {
		texts[i] = strings.Split(ansi.Wrap(o.text, max(w-pctW-4, 4), ""), "\n")
		for _, t := range texts[i] {
			tw = max(tw, ansi.StringWidth(t))
		}
	}
	rw := tw + 4 // a blank, the mark, a blank, the text, a blank
	if results {
		rw += pctW
	}
	for i, o := range opts {
		mark, col := optMark(&p.Poll, o, results)
		url, style := addr+strconv.Itoa(i), ""
		if url == hover {
			style = "\x1b[4m"
		}
		for j, t := range texts[i] {
			lead, end := "   ", ""
			if j == 0 {
				lead = " " + ink(col, mark) + " "
				if results {
					end = ink(cMuted, fmt.Sprintf("%*d%%", pctW-1, percent(o.voters, p.Results.TotalVoters)))
				}
			}
			spans = append(spans, linkSpan{len(out), 0, rw, url})
			out = append(out, paint(lead+style+ink(cFg, t)+strings.Repeat(" ", tw-ansi.StringWidth(t))+end, rw, cFg, cBoost))
		}
	}
	return append(out, ink(cMuted, cut(pollFoot(p), w))), spans
}

// percent is n of total, rounded.
func percent(n, total int) int {
	if total <= 0 {
		return 0
	}
	return (200*n + total) / (2 * total)
}

// vote does what a click on the option at addr means: choose it, or take it back when it is chosen. With several
// choices allowed the others stay. Every click is sent at once, like in Telegram.
func (m *model) vote(addr string) tea.Cmd {
	c := m.curChat()
	ids, ns, _ := strings.Cut(addr, ":")
	id, _ := strconv.Atoi(ids)
	n, err := strconv.Atoi(ns)
	i := indexOfID(m.lines(), id)
	if c == nil || err != nil || i < 0 {
		return nil
	}
	p := pollOf(&m.lines()[i])
	if p == nil {
		return nil
	}
	opts, voted := pollOpts(p)
	switch {
	case n < 0 || n >= len(opts):
		return nil
	case p.Poll.Closed:
		return m.toastCmd("Bình chọn đã đóng")
	case voted && (p.Poll.Quiz || p.Poll.RevotingDisabled):
		return m.toastCmd("Bình chọn này không cho đổi phiếu")
	case m.api == nil || m.voting: // one at a time: a double click must not vote and take it back
		return nil
	}
	req := &tg.MessagesSendVoteRequest{Peer: c.peer, MsgID: id}
	for j, o := range opts {
		if (j == n && !o.chosen) || (j != n && o.chosen && p.Poll.MultipleChoice) {
			req.Options = append(req.Options, o.option)
		}
	}
	m.voting, m.err = true, ""
	ctx, api := m.ctx, m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, pressWait)
		defer cancel()
		u, err := api.MessagesSendVote(ctx, req)
		if err != nil {
			return votedMsg{err: err}
		}
		var out []pollMsg // not announced as an update: read out of the answer, like our reactions
		for _, x := range updatesIn(u) {
			if v, ok := x.(*tg.UpdateMessagePoll); ok {
				out = append(out, toPollMsg(v))
			}
		}
		return votedMsg{polls: out}
	}
}

func toPollMsg(u *tg.UpdateMessagePoll) pollMsg {
	ev := pollMsg{id: u.PollID, res: u.Results}
	if p, ok := u.GetPoll(); ok {
		ev.poll = &p
	}
	return ev
}

func (m *model) onVoted(v votedMsg) {
	m.voting = false
	if v.err != nil {
		m.err = "bỏ phiếu lỗi: " + errText(v.err)
		return
	}
	for _, p := range v.polls {
		m.setPoll(p)
	}
	m.render()
}

func (m *model) onPoll(ev pollMsg) tea.Cmd {
	if m.setPoll(ev) {
		return tea.Batch(m.wait(), m.soon())
	}
	return m.wait()
}

// setPoll puts new results on the poll wherever it is cached (forwarded copies share its id); shown says that
// the open view has it. The message is copied, not changed: drawings are remembered by message.
func (m *model) setPoll(ev pollMsg) (shown bool) {
	open := m.mk()
	for mk, ls := range m.msgs {
		for i := range ls {
			p := pollOf(&ls[i])
			if p == nil || p.Poll.ID != ev.id {
				continue
			}
			media, msg := *p, *ls[i].msg
			media.Results = mergeResults(p.Results, ev.res)
			if ev.poll != nil {
				media.Poll = *ev.poll
			}
			msg.Media = &media
			ls[i].msg = &msg
			shown = shown || mk == open
		}
	}
	return shown
}

// mergeResults keeps our choice over a "min" update: that one is the same for everybody and does not know it.
func mergeResults(old, now tg.PollResults) tg.PollResults {
	if !now.Min {
		return now
	}
	if now.Results == nil {
		now.Results = old.Results
		return now
	}
	now.Results = slices.Clone(now.Results)
	for i := range now.Results {
		r := &now.Results[i]
		r.Chosen = slices.ContainsFunc(old.Results, func(o tg.PollAnswerVoters) bool { return o.Chosen && bytes.Equal(o.Option, r.Option) })
	}
	return now
}

// pollItem is the message menu's way to vote, for those who do not use the mouse.
func (m *model) pollItem(l line) *menuItem {
	p := pollOf(&l)
	if p == nil || p.Poll.Closed {
		return nil
	}
	return &menuItem{icon: icOpen, label: "Bỏ phiếu", hint: "›", run: func(m *model) tea.Cmd {
		var it []menuItem
		opts, _ := pollOpts(p)
		for i, o := range opts {
			addr, hint := strconv.Itoa(l.id)+":"+strconv.Itoa(i), ""
			if o.chosen {
				hint = "✓"
			}
			it = append(it, menuItem{label: cut(o.text, 40), hint: hint, run: func(m *model) tea.Cmd { return m.vote(addr) }})
		}
		m.subMenu("Bỏ phiếu", it)
		return nil
	}}
}
