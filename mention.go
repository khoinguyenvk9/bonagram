package main

// @mention suggestions in groups. Nothing is loaded in advance: typing "@" (at the start of a word) asks
// the server for matching members, one request per pause in typing; basic groups return all their members
// in one request, which is kept for filtering locally. Tab/Enter puts the choice in the input.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

const (
	mentionLimit = 20                     // members asked for in one search
	mentionPause = 150 * time.Millisecond // typing pause before asking the server
)

type member struct {
	id       int64
	hash     int64
	name     string
	username string
}

type (
	mentionTick struct{ seq int }
	mentionMsg  struct {
		seq  int
		key  string
		all  []member // basic group: everybody (the answer to the one request)
		some []member // supergroup: the matches of the search
		err  error
	}
)

func toMember(u tg.UserClass) (member, bool) {
	v, ok := u.(*tg.User)
	if !ok || v.Self || v.Deleted {
		return member{}, false
	}
	name := clean(strings.TrimSpace(v.FirstName + " " + v.LastName))
	if name == "" {
		name = clean(v.Username)
	}
	return member{v.ID, v.AccessHash, name, clean(v.Username)}, name != ""
}

func toMembers(us []tg.UserClass) []member {
	var out []member
	for _, u := range us {
		if m, ok := toMember(u); ok {
			out = append(out, m)
		}
	}
	return out
}

// loadMembers asks for the members matching q in a supergroup (some) or for the whole basic group (all).
func loadMembers(ctx context.Context, api *tg.Client, p tg.InputPeerClass, q string) (all, some []member, err error) {
	switch v := p.(type) {
	case *tg.InputPeerChannel:
		var f tg.ChannelParticipantsFilterClass = &tg.ChannelParticipantsRecent{}
		if q != "" {
			f = &tg.ChannelParticipantsSearch{Q: q}
		}
		res, err := api.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
			Channel: &tg.InputChannel{ChannelID: v.ChannelID, AccessHash: v.AccessHash}, Filter: f, Limit: mentionLimit,
		})
		if err != nil {
			return nil, nil, err
		}
		cp, ok := res.(*tg.ChannelsChannelParticipants)
		if !ok {
			return nil, nil, nil
		}
		return nil, toMembers(cp.Users), nil
	case *tg.InputPeerChat:
		full, err := api.MessagesGetFullChat(ctx, v.ChatID)
		if err != nil {
			return nil, nil, err
		}
		return toMembers(full.Users), nil, nil
	}
	return nil, nil, errors.New("không phải nhóm")
}

// filterMembers keeps the members whose name or username contains q (accents and case ignored).
func filterMembers(all []member, q string) []member {
	q = fold(q)
	var out []member
	for _, u := range all {
		if q == "" || strings.Contains(fold(u.name+" "+u.username), q) {
			if out = append(out, u); len(out) == mentionLimit {
				break
			}
		}
	}
	return out
}

// mentionToken finds the "@word" being typed right before the cursor: its start (a rune index) and the
// text after the "@". ok=false when the cursor is not in one.
func mentionToken(val string, pos int) (start int, q string, ok bool) {
	rs := []rune(val)
	pos = min(pos, len(rs))
	for i := pos - 1; i >= 0; i-- {
		switch {
		case rs[i] == '@':
			if i == 0 || unicode.IsSpace(rs[i-1]) {
				return i, string(rs[i+1 : pos]), true
			}
			return 0, "", false
		case unicode.IsSpace(rs[i]):
			return 0, "", false
		}
	}
	return 0, "", false
}

func (m *model) mentionOff() {
	m.mactive, m.mc = false, nil
}

// mentionCheck runs after the input changed: starts, updates or ends the suggestions.
func (m *model) mentionCheck() tea.Cmd {
	c := m.curChat()
	if c == nil || m.api == nil || c.key[0] == 'u' {
		return nil
	}
	start, q, ok := mentionToken(m.in.Value(), m.in.Position())
	if !ok {
		m.mentionOff()
		return nil
	}
	if m.mactive && start == m.mstart && q == m.mq {
		return nil
	}
	m.mactive, m.mstart, m.mq = true, start, q
	m.mseq++
	seq := m.mseq
	if all, cached := m.members[c.key]; cached {
		m.setCandidates(filterMembers(all, q))
		return nil
	}
	return tea.Tick(mentionPause, func(time.Time) tea.Msg { return mentionTick{seq} })
}

func (m *model) setCandidates(us []member) {
	m.mc, m.msel = us, 0
	if m.known == nil {
		m.known = map[string]bool{}
	}
	for _, u := range us {
		if u.username != "" {
			m.known[strings.ToLower(u.username)] = true
		}
	}
}

func (m *model) onMentionTick(t mentionTick) tea.Cmd {
	c := m.curChat()
	if t.seq != m.mseq || !m.mactive || c == nil {
		return nil
	}
	ctx, api, p, q, key := m.ctx, m.api, c.peer, m.mq, c.key
	return func() tea.Msg {
		all, some, err := loadMembers(ctx, api, p, q)
		return mentionMsg{t.seq, key, all, some, err}
	}
}

func (m *model) onMention(r mentionMsg) tea.Cmd {
	if r.err != nil {
		m.mentionOff()
		return m.toastCmd("không xem được thành viên: " + errText(r.err))
	}
	if r.all != nil {
		if m.members == nil {
			m.members = map[string][]member{}
		}
		m.members[r.key] = r.all
	}
	if r.seq != m.mseq || !m.mactive {
		return nil
	}
	if c := m.curChat(); c == nil || c.key != r.key {
		return nil
	}
	if r.all != nil {
		m.setCandidates(filterMembers(r.all, m.mq))
	} else {
		m.setCandidates(r.some)
	}
	return nil
}

// mentionKey handles the keys of the open suggestions.
func (m *model) mentionKey(s string) bool {
	switch s {
	case "up":
		m.msel = (m.msel + len(m.mc) - 1) % len(m.mc)
	case "down":
		m.msel = (m.msel + 1) % len(m.mc)
	case "tab", "enter":
		m.pickMention(m.mc[m.msel])
		return true
	case "esc":
		m.mentionOff()
		return true
	default:
		return false
	}
	return true
}

// pickMention replaces the "@word" before the cursor by the member. Somebody without a username can only be
// mentioned through an entity, which is attached when the message is sent (see mentionEnts).
func (m *model) pickMention(u member) {
	rs := []rune(m.in.Value())
	pos := min(m.in.Position(), len(rs))
	tok := "@" + u.username
	if u.username == "" {
		tok = "@" + u.name
		m.pend = append(m.pend, u)
	}
	out := string(rs[:m.mstart]) + tok + " "
	n := len([]rune(out))
	m.in.SetValue(out + string(rs[pos:]))
	m.in.SetCursor(n)
	m.mentionOff()
}

// tag is a name in a text: its place, in bytes.
type tag struct {
	from, to int
	who      member
}

// pendTags finds the picked members without a username in text, each once, in the order they were picked.
func pendTags(text string, pend []member) []tag {
	var out []tag
	from := 0
	for _, u := range pend {
		tok := "@" + u.name
		i := strings.Index(text[from:], tok)
		if i < 0 {
			continue
		}
		i += from
		from = i + len(tok)
		out = append(out, tag{i, from, u})
	}
	return out
}

// mentionEnts turns the picked members without a username into mention entities of text.
func (m *model) mentionEnts(text string) []tg.MessageEntityClass {
	var out []tg.MessageEntityClass
	for _, t := range pendTags(text, m.pend) {
		out = append(out, &tg.InputMessageEntityMentionName{
			Offset: len(utf16.Encode([]rune(text[:t.from]))), Length: len(utf16.Encode([]rune(text[t.from:t.to]))),
			UserID: &tg.InputUser{UserID: t.who.id, AccessHash: t.who.hash},
		})
	}
	m.pend = nil
	return out
}

// tagged are the names in the box that reach somebody, as [from, to) in runes, for the box to colour: members
// picked without a username, and usernames that were among the suggestions of this run.
func (m *model) tagged() [][2]int {
	if !slices.Contains(m.in.val, '@') {
		return nil
	}
	var out [][2]int
	text := m.in.Value()
	for _, t := range pendTags(text, m.pend) {
		from := utf8.RuneCountInString(text[:t.from])
		out = append(out, [2]int{from, from + utf8.RuneCountInString(text[t.from:t.to])})
	}
	word := func(r rune) bool { return r == '_' || r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
	for i, r := range m.in.val {
		if r != '@' || i > 0 && !unicode.IsSpace(m.in.val[i-1]) {
			continue
		}
		end := i + 1
		for end < len(m.in.val) && word(m.in.val[end]) {
			end++
		}
		if m.known[strings.ToLower(string(m.in.val[i+1:end]))] {
			out = append(out, [2]int{i, end})
		}
	}
	slices.SortFunc(out, func(a, b [2]int) int { return a[0] - b[0] })
	return out
}
