package main

// What keeps the app true to Telegram: whether the connection is up, stretches of messages that could not be
// recovered after a long sleep, and what other devices change (mute, pins, the Archive).
// Every handler of an event from the channel re-arms wait().

import (
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

// The folders a chat is in on the server (Dialog.FolderID); the tabs above the list are something else.
const (
	mainFolder    = 0
	archiveFolder = 1
)

const (
	connGrace  = 2 * time.Second // a shorter loss is not shown: gotd is usually back by then
	resyncWait = 3 * time.Second // the holes of many chats are found together: one reload of the list for all

	pingEvery = 20 * time.Second // gotd's minute left a dead connection unnoticed for up to 75 s after a sleep
	pingWait  = 15 * time.Second
)

// connState is when the connection to Telegram was lost (unix ns), 0 while it is up. gotd's callback writes it,
// View reads it.
type connState struct{ lost atomic.Int64 }

func (s *connState) set(up bool, now time.Time) {
	if up {
		s.lost.Store(0)
		return
	}
	s.lost.CompareAndSwap(0, now.UnixNano()) // trying again and failing is still the same loss
}

// down says that the connection has been away long enough to tell. A nil state (tests) is up.
func (s *connState) down(now time.Time) bool {
	if s == nil {
		return false
	}
	t := s.lost.Load()
	return t != 0 && now.UnixNano()-t >= int64(connGrace)
}

type (
	connMsg  struct{} // the connection went up or down: connState says which
	connTick struct{} // connGrace is over: draw again

	// gapMsg: Telegram did not replay what was missed in chat key ("": in private chats and basic groups).
	gapMsg     struct{ key string }
	resyncTick struct{}

	// muteMsg: chat key is muted until then (unix; 0 = not muted).
	muteMsg struct {
		key   string
		until int
	}
	pinMoveMsg struct {
		key    string
		pinned bool
	}
	pinOrderMsg struct { // the pinned chats, from the top; unknown: the update did not say
		order   []string
		unknown bool
	}
	folderMoveMsg map[string]int // chat key → the folder it is in now
)

func (m *model) onConn() tea.Cmd {
	return tea.Batch(m.wait(), tea.Tick(connGrace, func(time.Time) tea.Msg { return connTick{} }))
}

// inChat says whether message view mk belongs to chat key: the chat itself, or a topic of it.
func inChat(mk, key string) bool { return mk == key || strings.HasPrefix(mk, key+"#") }

// onGap forgets the cached messages that may have a hole, so opening the chat reads them again. The open view is
// read again at once when the user is at its end; one reading further up is not moved: the view becomes an old
// stretch (detached), which says so and goes to the newest messages with Esc.
func (m *model) onGap(ev gapMsg) tea.Cmd {
	cmds, open := []tea.Cmd{m.wait(), m.resyncCmd()}, m.mk()
	for mk := range m.msgs {
		switch {
		case ev.key != "" && !inChat(mk, ev.key):
		case mk != open:
			m.forget(mk)
		case m.detached[mk]:
		case m.vp.AtBottom():
			cmds = append(cmds, m.refresh(m.cur))
		default:
			m.detached[mk] = true
			m.layout()
		}
	}
	return tea.Batch(cmds...)
}

// notSent are our messages Telegram has not taken (on their way, or failed): they exist only here, so whatever
// reads a chat again must put them back.
func notSent(ls []line) []line {
	var out []line
	for _, l := range ls {
		if l.out && l.id == 0 {
			out = append(out, l)
		}
	}
	return out
}

// forget drops the cached messages of view mk but what was not sent: opening it reads them again (enter).
func (m *model) forget(mk string) {
	if left := notSent(m.msgs[mk]); left != nil {
		m.msgs[mk], m.stale[mk] = left, true
		return
	}
	delete(m.msgs, mk)
}

// resyncCmd reads the chat list again shortly, once for all the reasons that come meanwhile.
func (m *model) resyncCmd() tea.Cmd {
	if m.resync {
		return nil
	}
	m.resync = true
	return tea.Tick(resyncWait, func(time.Time) tea.Msg { return resyncTick{} })
}

// quiet says that chat c makes no notice at time at; a mute that ran out is taken off.
func (c *chat) quiet(at time.Time) bool {
	if c.muted && c.muteTill != 0 && int(at.Unix()) >= c.muteTill {
		c.muted, c.muteTill = false, 0
	}
	return c.muted
}

func (m *model) onMuteMoved(ev muteMsg) tea.Cmd {
	set := func(c *chat) { c.muted, c.muteTill = ev.until > int(time.Now().Unix()), ev.until }
	if i := m.index(ev.key); i >= 0 {
		set(&m.chats[i])
	} else if c, ok := m.archived[ev.key]; ok {
		set(&c)
		m.archived[ev.key] = c
	}
	return m.wait()
}

func (m *model) onPinOrder(ev pinOrderMsg) tea.Cmd {
	if ev.unknown {
		return tea.Batch(m.wait(), m.resyncCmd())
	}
	var gone []string
	for _, c := range m.chats {
		if c.pinned && !slices.Contains(ev.order, c.key) {
			gone = append(gone, c.key)
		}
	}
	for _, k := range gone {
		m.repin(k, false)
	}
	for _, k := range slices.Backward(ev.order) { // each goes to the top: the first one last
		m.repin(k, true)
	}
	return m.wait()
}

// onFolderMove follows chats put in or taken out of the Archive on another device.
func (m *model) onFolderMove(ev folderMoveMsg) tea.Cmd {
	for key, folder := range ev {
		i := m.index(key)
		a, hidden := m.archived[key]
		switch {
		case folder == mainFolder && hidden:
			delete(m.archived, key)
			if i < 0 {
				m.chats = append(m.chats, a)
				m.repin(key, false) // to its place by date
			}
		case folder == archiveFolder && i >= 0:
			c := m.chats[i]
			c.pinned = false
			m.archived[key] = c
			if key != m.cur { // the open chat goes with the next reload of the list
				m.chats = append(m.chats[:i:i], m.chats[i+1:]...)
			}
		}
	}
	m.fixTop()
	return m.wait()
}

// stays are the chats of the list that a fresh list from the server lacks but that must not go: the open one, and
// archived ones a new message brought back (the server may still have them in the Archive).
func (m *model) stays(fresh []chat, archived map[string]chat) []chat {
	have := make(map[string]bool, len(fresh))
	for i := range fresh {
		have[fresh[i].key] = true
	}
	var out []chat
	for _, c := range m.chats {
		if _, still := archived[c.key]; !have[c.key] && (c.key == m.cur || c.popped && (still || archived == nil)) {
			out = append(out, c)
		}
	}
	return out
}

// archivedLike are the archived chats whose name matches q, newest first: the list hides them, a search finds them.
func (m *model) archivedLike(q string) []chat {
	if q = fold(strings.TrimPrefix(strings.TrimSpace(q), "@")); q == "" {
		return nil
	}
	var out []chat
	for _, c := range m.archived {
		if m.index(c.key) < 0 && strings.Contains(m.foldName(c.title+" "+c.username), q) {
			c.popped = true // opened, it stays in the list
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b chat) int { return b.date - a.date })
	return out
}

// dialogKeys are the chat keys of the dialogs an update names.
func dialogKeys(ps []tg.DialogPeerClass) []string {
	var out []string
	for _, p := range ps {
		if d, ok := p.(*tg.DialogPeer); ok {
			out = append(out, peerKey(d.Peer))
		}
	}
	return out
}
