package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
)

func answer(text, opt string) tg.PollAnswerClass {
	return &tg.PollAnswer{Text: tg.TextWithEntities{Text: text}, Option: []byte(opt)}
}

func votes(opt string, n int, mine bool) tg.PollAnswerVoters {
	return tg.PollAnswerVoters{Option: []byte(opt), Voters: n, Chosen: mine}
}

// pollModel is a chat whose only message (id 9) is a poll with id 77.
func pollModel(t *testing.T, change func(*tg.MessageMediaPoll)) *actionModel {
	t.Helper()
	a := newActionModel(t)
	p := &tg.MessageMediaPoll{Poll: tg.Poll{ID: 77, Question: tg.TextWithEntities{Text: "Trưa nay ăn gì?"},
		Answers: []tg.PollAnswerClass{answer("Phở\x1b[2J", "a"), answer("Cơm tấm", "b"), answer("Bún chả", "c")}}}
	if change != nil {
		change(p)
	}
	msg := &tg.Message{ID: 9, Media: p}
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 9, from: "Đạt", sender: "u1", text: mediaTag(p), at: time.Now(), msg: msg}}})
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	return a
}

// pollCell is a screen cell on the row of the n-th option.
func pollCell(t *testing.T, m *model, n string) (x, y int) {
	t.Helper()
	for _, l := range m.links {
		if strings.HasPrefix(l.url, pollURL) && strings.HasSuffix(l.url, ":"+n) {
			return m.side + 1 + l.x0 + 1, m.msgY() + l.row - m.vp.YOffset
		}
	}
	t.Fatalf("option %s is not on screen: %+v", n, m.links)
	return 0, 0
}

func (a *actionModel) pollRow(t *testing.T, text string) string {
	t.Helper()
	for _, r := range strings.Split(ansi.Strip(a.mm.View()), "\n") {
		if strings.Contains(r, text) {
			return r
		}
	}
	t.Fatalf("%q is not on screen:\n%s", text, ansi.Strip(a.mm.View()))
	return ""
}

func (a *actionModel) vote(t *testing.T, n string) *tg.MessagesSendVoteRequest {
	t.Helper()
	before := len(asked[*tg.MessagesSendVoteRequest](a.rec))
	x, y := pollCell(t, a.m(), n)
	a.runNow(clickAt(a.send, x, y))
	rs := asked[*tg.MessagesSendVoteRequest](a.rec)
	if len(rs) != before+1 {
		t.Fatalf("%d votes were sent, want 1", len(rs)-before)
	}
	return rs[len(rs)-1]
}

func TestVoteInAPoll(t *testing.T) {
	a := pollModel(t, nil)
	v := a.mm.View()
	if strings.Contains(v, "\x1b[2J") || !strings.Contains(ansi.Strip(v), "○ Cơm tấm") || strings.Contains(ansi.Strip(v), "%") {
		t.Fatalf("options to choose from, no results before voting:\n%s", ansi.Strip(v))
	}
	if r := a.pollRow(t, "ẩn danh"); !strings.Contains(r, "0 phiếu") {
		t.Fatalf("under the poll: %q", r)
	}
	frameOK(t, *a.m())

	a.rec.reply = &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateMessagePoll{PollID: 77,
		Results: tg.PollResults{TotalVoters: 4, Results: []tg.PollAnswerVoters{votes("a", 1, false), votes("b", 3, true), votes("c", 0, false)}}}}}
	req := a.vote(t, "1")
	if req.MsgID != 9 || len(req.Options) != 1 || string(req.Options[0]) != "b" || a.m().browse {
		t.Fatalf("request %+v, browse %v", req, a.m().browse)
	}
	if r := a.pollRow(t, "Cơm tấm"); !strings.Contains(r, "● Cơm tấm") || !strings.Contains(r, "75%") {
		t.Fatalf("the vote and the results: %q", r)
	}
	frameOK(t, *a.m())

	// somebody else votes: that update does not know what we chose
	a.send(pollMsg{id: 77, res: tg.PollResults{Min: true, TotalVoters: 5, Results: []tg.PollAnswerVoters{votes("a", 2, false), votes("b", 3, false), votes("c", 0, false)}}})
	a.send(renderTick{})
	if r := a.pollRow(t, "Cơm tấm"); !strings.Contains(r, "● Cơm tấm") || !strings.Contains(r, "60%") {
		t.Fatalf("live results: %q", r)
	}

	// the same option again takes the vote back
	a.rec.reply = &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateMessagePoll{PollID: 77, Results: tg.PollResults{TotalVoters: 4}}}}
	if req := a.vote(t, "1"); len(req.Options) != 0 {
		t.Fatalf("taking a vote back sends no option: %q", req.Options)
	}
	if r := a.pollRow(t, "Cơm tấm"); !strings.Contains(r, "○ Cơm tấm") || strings.Contains(r, "%") {
		t.Fatalf("no vote any more: %q", r)
	}
}

func TestVoteForSeveralOptions(t *testing.T) {
	a := pollModel(t, func(p *tg.MessageMediaPoll) {
		p.Poll.MultipleChoice, p.Poll.PublicVoters = true, true
		p.Results = tg.PollResults{TotalVoters: 1, Results: []tg.PollAnswerVoters{votes("a", 1, true), votes("b", 0, false), votes("c", 0, false)}}
	})
	if r := a.pollRow(t, "công khai"); !strings.Contains(r, "chọn nhiều") {
		t.Fatalf("that others see the vote must be said before voting: %q", r)
	}
	if req := a.vote(t, "2"); len(req.Options) != 2 || string(req.Options[0]) != "a" || string(req.Options[1]) != "c" {
		t.Fatalf("added to the choice: %q", req.Options)
	}
	if req := a.vote(t, "0"); len(req.Options) != 0 {
		t.Fatalf("the only choice taken off: %q", req.Options)
	}
}

func TestPollsThatTakeNoVote(t *testing.T) {
	mine := tg.PollResults{TotalVoters: 1, Results: []tg.PollAnswerVoters{votes("a", 1, true), {Option: []byte("b"), Correct: true}, votes("c", 0, false)}}
	for name, change := range map[string]func(*tg.MessageMediaPoll){
		"closed":        func(p *tg.MessageMediaPoll) { p.Poll.Closed = true },
		"answered quiz": func(p *tg.MessageMediaPoll) { p.Poll.Quiz, p.Results = true, mine },
		"no revoting":   func(p *tg.MessageMediaPoll) { p.Poll.RevotingDisabled, p.Results = true, mine },
	} {
		a := pollModel(t, change)
		x, y := pollCell(t, a.m(), "1")
		clickAt(a.send, x, y)
		if n := len(asked[*tg.MessagesSendVoteRequest](a.rec)); n != 0 || a.m().toast == "" {
			t.Errorf("%s: %d votes sent, notice %q", name, n, a.m().toast)
		}
		if name == "answered quiz" {
			if r := a.pollRow(t, "Cơm tấm"); !strings.Contains(r, "✓ Cơm tấm") {
				t.Errorf("the right answer: %q", r)
			}
			if r := a.pollRow(t, "Phở"); !strings.Contains(r, "✗ Phở") {
				t.Errorf("the wrong one we gave: %q", r)
			}
		}
	}
}

func TestVoteErrorsAndDoubleClicks(t *testing.T) {
	a := pollModel(t, nil)
	x, y := pollCell(t, a.m(), "0")
	if clickAt(a.send, x, y) == nil {
		t.Fatal("a click votes")
	}
	if clickAt(a.send, x, y) != nil {
		t.Fatal("a double click must not vote and take it back")
	}
	a.send(votedMsg{err: errStalled})
	if a.m().voting || !strings.Contains(a.m().err, "bỏ phiếu lỗi") {
		t.Fatalf("voting %v err %q", a.m().voting, a.m().err)
	}
}

// Long options are read whole, and the menu votes without a mouse.
func TestPollLongOptionAndMenu(t *testing.T) {
	long := strings.Repeat("rất dài ", 20) + "HẾT"
	a := pollModel(t, func(p *tg.MessageMediaPoll) { p.Poll.Answers = append(p.Poll.Answers, answer(long, "d")) })
	a.pollRow(t, "HẾT")
	frameOK(t, *a.m())
	m := a.m()
	it := m.pollItem(m.lines()[0])
	if it == nil {
		t.Fatal("no menu item")
	}
	m.menu = &ctxMenu{}
	it.run(m)
	if m.menu == nil || len(m.menu.items) != 4 || m.menu.items[1].label != "Cơm tấm" {
		t.Fatalf("menu %+v", m.menu)
	}
	if m.pollItem(line{id: 1}) != nil {
		t.Fatal("offered on a message without a poll")
	}
}
