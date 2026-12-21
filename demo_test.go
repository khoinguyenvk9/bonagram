package main

// The demo video for the README, drawn from fake data (no Telegram account is used):
//
//	BONAGRAM_VIDEO=<folder> go test -run TestDemoVideo .
//
// writes one HTML page per frame (the frame under a caption bar) and frames.txt, the order and how long each
// frame stays, for ffmpeg's concat input; scripts/video.sh turns them into docs/demo.mp4 and docs/demo.gif.

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gotd/td/tg"
	"github.com/muesli/termenv"
)

// film collects the frames of the video.
type film struct {
	t       *testing.T
	dir     string
	n       int
	list    strings.Builder
	caption string
}

// shot adds a frame shown for sec seconds, under the current caption ([Key] is drawn as a key cap).
func (f *film) shot(frame string, sec float64) {
	f.t.Helper()
	f.n++
	name := fmt.Sprintf("f%04d", f.n)
	cap := html.EscapeString(f.caption)
	cap = strings.NewReplacer("[", `<b class="k">`, "]", "</b>").Replace(cap)
	page := strings.Replace(shotHTML(frame), "<pre>", `<div class="w"><div class="cap"><i></i>`+cap+`</div><pre>`, 1) + "</div>"
	page = strings.Replace(page, "</style>", `.w{display:inline-block;background:`+cBg+`}
.cap{height:50px;line-height:50px;padding:0 18px;background:`+cPanel+`;color:`+cFg+`;font:19px -apple-system,Helvetica,sans-serif;white-space:nowrap}
.cap i{display:inline-block;width:4px;height:22px;background:`+cAccent+`;vertical-align:-4px;margin-right:12px}
.k{font:bold 15px Menlo,monospace;background:`+cKey+`;color:`+cAccent+`;padding:3px 7px;border-radius:4px;margin:0 2px}
pre{display:block}
</style>`, 1)
	if err := os.WriteFile(filepath.Join(f.dir, name+".html"), []byte(page), 0o644); err != nil {
		f.t.Fatal(err)
	}
	fmt.Fprintf(&f.list, "file '%s.png'\nduration %.3f\n", name, sec)
}

// view is the frame of the model as it stands.
func (f *film) view(a *actionModel, sec float64) { f.t.Helper(); f.shot(a.mm.View(), sec) }

// typing types s one key at a time, a frame per key. The commands the keys return (typing notices, the pause
// before a server search) are not run: the frames show what the app draws at once.
func (f *film) typing(a *actionModel, s string, sec float64) {
	f.t.Helper()
	for _, r := range s {
		a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		f.view(a, sec)
	}
}

func TestDemoVideo(t *testing.T) {
	dir := os.Getenv("BONAGRAM_VIDEO")
	if dir == "" {
		t.Skip("set BONAGRAM_VIDEO=<folder> to draw the demo video frames")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	oldK, oldR := kitty, rawProto
	kitty, rawProto = false, ""
	defer func() { kitty, rawProto = oldK, oldR }()
	f := &film{t: t, dir: dir}
	key := func(a *actionModel, k tea.KeyType) { a.send(tea.KeyMsg{Type: k}) }
	y, mo, d := time.Now().Date()
	at := func(h, mi int) time.Time { return time.Date(y, mo, d, h, mi, 0, 0, time.Local) }

	// the main picture
	a := demoModel(t)
	f.caption = "bonagram: Telegram in your terminal, in about 25 MB of memory"
	f.view(a, 3.2)

	// folders
	f.caption = "Your Telegram folders as tabs   [Ctrl+Shift+↓]"
	for i := 0; i < 4; i++ {
		key(a, tea.KeyCtrlShiftDown)
		f.view(a, 0.9)
	}

	// find a chat, open it
	f.caption = "Find any chat as you type, accents optional   [Ctrl+K]"
	key(a, tea.KeyCtrlK)
	f.view(a, 0.5)
	f.typing(a, "lan", 0.3)
	f.view(a, 0.6)
	key(a, tea.KeyEnter)
	m := a.m()
	m.typing = map[string][]typer{}
	a.set(m)
	a.send(histMsg{mk: "u2", key: "u2", lines: []line{
		{id: 26, from: "Lan Phương", sender: "u2", text: "Chiều nay bạn rảnh không? Mình muốn hỏi về bản thiết kế", at: at(9, 20)},
		{id: 27, from: "Bạn", out: true, text: "Rảnh từ 3h nhé", at: at(9, 25)},
		{id: 28, from: "Lan Phương", sender: "u2", text: "Tuyệt, vậy mai gặp ở văn phòng", at: at(9, 30)},
		{id: 30, from: "Bạn", out: true, text: "ok nhé, mai gặp", at: at(9, 32)},
	}})
	f.view(a, 1.2)

	// write and send
	f.caption = "Markdown as you type: **bold**, `code`, links   [Enter] sends"
	f.typing(a, "Mai **9h** họp nhé, nhớ mang `laptop`", 0.06)
	f.view(a, 0.7)
	key(a, tea.KeyEnter)
	f.view(a, 1.5)

	// notices
	f.caption = "New messages ring a bell and show a notice"
	a.send(newMsg{key: "c9", title: "Nhóm Dev Go Việt Nam", line: line{id: 9, from: "Hà", sender: "u12", text: "Mọi người ơi, 15h demo bản mới nhé", at: at(15, 12)}})
	f.view(a, 2.6)
	f.caption = "…and so do reactions to your messages"
	a.send(reactMsg{key: "u1", id: 3, rs: []reaction{{"♥", 1, false}}, news: []newReact{{"u1", "Minh Anh", "♥"}}})
	f.view(a, 2.6)

	// the group
	f.caption = "Code with a copy button, replies, files, locations, pinned messages"
	key(a, tea.KeyCtrlK)
	f.typing(a, "dev", 0.25)
	key(a, tea.KeyEnter)
	m = a.m()
	m.toast = ""
	a.set(m)
	f.view(a, 3)

	// right-click menu, who reacted
	f.caption = "Right-click a message: react, reply, edit, forward, pin, copy"
	m = a.m()
	m.openMenu(60, msgRow(t, m, 2))
	a.set(m)
	f.view(a, 2.6)
	f.caption = "See who reacted"
	a.rec.users = []tg.UserClass{
		&tg.User{ID: 11, FirstName: "Bình"}, &tg.User{ID: 13, FirstName: "Nhung"}, &tg.User{ID: 4, FirstName: "Quang", LastName: "Huy"},
		&tg.User{ID: 100, FirstName: "Tôi", Self: true},
	}
	a.rec.reactors = []tg.MessagePeerReaction{
		{PeerID: &tg.PeerUser{UserID: 100}, Reaction: &tg.ReactionEmoji{Emoticon: "♥"}, My: true},
		{PeerID: &tg.PeerUser{UserID: 11}, Reaction: &tg.ReactionEmoji{Emoticon: "♥"}},
		{PeerID: &tg.PeerUser{UserID: 13}, Reaction: &tg.ReactionEmoji{Emoticon: "♥"}},
		{PeerID: &tg.PeerUser{UserID: 4}, Reaction: &tg.ReactionEmoji{Emoticon: "👍"}},
	}
	m = a.m()
	for i, it := range m.menu.items {
		if it.label == "Ai đã thả react" {
			cmd := m.pickMenu(i)
			a.set(m)
			a.run(cmd)
			break
		}
	}
	f.view(a, 2.4)
	key(a, tea.KeyEsc)
	m = a.m()
	m.menu = nil
	a.set(m)

	// forward
	f.caption = "Forward with a search popup: pick a chat, then confirm"
	m = a.m()
	m.startForward(m.lines()[indexOfID(m.lines(), 7)])
	a.set(m)
	f.view(a, 0.8)
	f.typing(a, "minh", 0.25)
	key(a, tea.KeyEnter)
	f.view(a, 1.6)
	m = a.m()
	m.fw = nil
	a.set(m)

	// search in the chat
	f.caption = "Search inside a chat, matches highlighted   [Ctrl+F]"
	m = a.m()
	m.browse = false
	m.in.Focus()
	a.set(m)
	key(a, tea.KeyCtrlF)
	f.view(a, 0.5)
	f.typing(a, "test", 0.3)
	m = a.m()
	a.send(searchMsg{seq: m.ms.seq, q: "test", lines: searchDemo()})
	f.view(a, 1.3)
	for i := 0; i < 2; i++ {
		key(a, tea.KeyDown)
		f.view(a, 0.7)
	}
	key(a, tea.KeyEsc)

	// a file on its way
	f.caption = "Send files, photos and videos with progress   [Ctrl+X] cancels"
	m = a.m()
	m.browse, m.bsel = false, 0
	m.in.Focus()
	m.typing = map[string][]typer{}
	x := newXfer("demo-sprint-12.mp4", 350<<20, false)
	m.xfers = []*xfer{x}
	a.set(m)
	for _, mb := range []int64{20, 75, 140, 205, 270, 330} {
		m = a.m()
		x.parts[1] = mb << 20
		m.note = x.text()
		m.render()
		a.set(m)
		f.view(a, 0.5)
	}
	m = a.m()
	m.xfers, m.note = nil, ""
	a.set(m)

	// folded list
	f.caption = "Narrow window? The chat list folds into initials"
	m = a.m()
	m.folded = true
	a.set(m)
	a.send(tea.WindowSizeMsg{Width: shotW, Height: shotH})
	m = a.m()
	m.open(m.index("u2"))
	a.set(m)
	f.view(a, 2.6)

	// the end
	a = demoModel(t)
	f.caption = "Free and open source: github.com/khoinguyenvk9/bonagram"
	f.view(a, 3.4)

	last := fmt.Sprintf("file 'f%04d.png'\n", f.n) // the concat input drops the last duration unless the file is repeated
	if err := os.WriteFile(filepath.Join(dir, "frames.txt"), []byte(f.list.String()+last), 0o644); err != nil {
		t.Fatal(err)
	}
}
