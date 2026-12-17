package main

// Writing to someone seen in a group: a click on the name above a message, or "Nhắn riêng" in its right-click
// menu, opens the private chat. A person who is not in the chat list is looked up through the message itself
// (InputUserFromMessage), so it works for people without a username, whom the search cannot find.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/tg"
)

// senderURL starts the address of a name in m.links (the message id follows), so a name is hovered and clicked
// like a link. It never leaves the app: the terminal is not told about it.
const senderURL = "sender:"

// senderMsg answers the lookup of a sender started in view mk.
type senderMsg struct {
	mk  string
	c   chat
	err error
}

// canWriteTo says whether l has an author, other than you, to open a private chat with (not an anonymous
// admin or a channel, and not in the private chat itself).
func (m *model) canWriteTo(c *chat, l line) bool {
	return c != nil && !l.out && l.id != 0 && strings.HasPrefix(l.sender, "u") && l.sender != c.key && l.sender != m.selfKey
}

// clickSender opens the chat with the author of the message a name's address points at.
func (m *model) clickSender(id string) tea.Cmd {
	n, _ := strconv.Atoi(id)
	if i := indexOfID(m.lines(), n); n != 0 && i >= 0 {
		return m.openSender(m.lines()[i])
	}
	return nil
}

func (m *model) openSender(l line) tea.Cmd {
	c := m.curChat()
	if !m.canWriteTo(c, l) {
		return nil
	}
	if i := m.index(l.sender); i >= 0 {
		return m.open(i)
	}
	uid, err := strconv.ParseInt(l.sender[1:], 10, 64)
	if err != nil || m.api == nil {
		return nil
	}
	id := l.id
	if l.gone { // Telegram no longer has this one: another message of theirs will do
		for _, o := range m.lines() {
			if o.sender == l.sender && !o.gone && o.id != 0 {
				id = o.id
			}
		}
	}
	m.err, m.note = "", "Đang mở chat với "+l.from+"…"
	ctx, api, p, mk := m.ctx, m.api, c.peer, m.mk()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		u, err := loadSender(ctx, api, p, id, uid)
		return senderMsg{mk, u, err}
	}
}

func loadSender(ctx context.Context, api *tg.Client, p tg.InputPeerClass, id int, uid int64) (chat, error) {
	us, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserFromMessage{Peer: p, MsgID: id, UserID: uid}})
	if err != nil {
		return chat{}, err
	}
	for _, uc := range us {
		if u, ok := uc.(*tg.User); ok && u != nil && u.ID == uid {
			who := &tg.PeerUser{UserID: uid}
			ent := peer.NewEntities(map[int64]*tg.User{uid: u}, nil, nil)
			c := chat{key: peerKey(who), title: peerTitle(ent, who), username: u.Username, peer: &tg.InputPeerUser{UserID: uid, AccessHash: u.AccessHash}}
			kindOf(&c, ent, who)
			return c, nil
		}
	}
	return chat{}, errors.New("Telegram không cho biết người này")
}

// onSender opens the chat that was looked up, unless you went to another one meanwhile.
func (m *model) onSender(r senderMsg) tea.Cmd {
	if r.mk != m.mk() {
		return nil
	}
	m.note = ""
	if r.err != nil {
		m.err = "mở chat lỗi: " + errText(r.err)
		return nil
	}
	return m.openPeer(r.c)
}
