package main

// Searching the messages of every chat: Ctrl+K lists them under the chats and people it finds. A result is an
// entry of m.found like theirs, a copy of its chat with hit set; choosing it opens the chat at that message.

import (
	"context"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/tg"
)

const (
	hitsMax = 30 // messages asked for; no paging, like the search in one chat
	hitLead = 8  // runes kept before the match in a list row
)

// searchAll asks the server for the newest messages of all chats that contain q.
func searchAll(ctx context.Context, api *tg.Client, q string) ([]chat, error) {
	res, err := api.MessagesSearchGlobal(ctx, &tg.MessagesSearchGlobalRequest{
		Q: q, Filter: &tg.InputMessagesFilterEmpty{}, OffsetPeer: &tg.InputPeerEmpty{}, Limit: hitsMax,
	})
	if err != nil {
		return nil, err
	}
	mm, ok := res.(tg.ModifiedMessagesMessages)
	if !ok {
		return nil, nil
	}
	ent := entitiesOf(mm)
	var out []chat
	for _, mc := range mm.GetMessages() {
		msg, ok := mc.(*tg.Message)
		if !ok {
			continue
		}
		l, _ := toLine(msg, ent)
		key := peerKey(msg.PeerID)
		in, err := ent.ExtractPeer(msg.PeerID)
		if key == "" || err != nil {
			continue
		}
		user, forum := peerExtra(ent, msg.PeerID)
		c := chat{key: key, title: peerTitle(ent, msg.PeerID), username: user, peer: in, forum: forum, date: msg.Date, hit: msg.ID}
		if forum {
			c.topic = l.topic
		}
		kindOf(&c, ent, msg.PeerID)
		text := flat(l.text)
		who := strings.TrimSuffix(previewOf(key, l), text) // "Lan: " in a group: it stays whatever part of the text is shown
		before, match, after := excerpt(text, matchAt(text, q), hitLead)
		c.last = ink(cMuted, who+before) + inkB(cAccent, match) + ink(cMuted, after)
		out = append(out, c)
	}
	return out, nil
}

// entitiesOf are the people and groups an answer with messages names.
func entitiesOf(mm tg.ModifiedMessagesMessages) peer.Entities {
	chats := tg.ChatClassArray(mm.GetChats())
	return peer.NewEntities(tg.UserClassArray(mm.GetUsers()).UserToMap(), chats.ChatToMap(), chats.ChannelToMap())
}

// hitHead is the heading above the first message found.
func hitHead(w int) string {
	const label = "Tin nhắn "
	rule := strings.Repeat("─", max(w-2*listPad-ansi.StringWidth(label), 0))
	return paint(strings.Repeat(" ", listPad)+ink(cMuted, label)+ink(cDivider, rule), w, cFg, cPanel)
}
