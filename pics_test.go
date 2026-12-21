package main

import (
	"context"
	"encoding/base64"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

func photoMsg(id int) *tg.Message {
	return &tg.Message{ID: id, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{ID: int64(id), Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 320}, &tg.PhotoSize{Type: "y", W: 1280, H: 1280}, &tg.PhotoSize{Type: "w", W: 2560, H: 2560}}}}}
}

func TestPicLoc(t *testing.T) {
	if l, ok := picLoc(photoMsg(1)).(*tg.InputPhotoFileLocation); !ok || l.ThumbSize != "y" {
		t.Fatalf("the 1280 px size is enough: %+v", l)
	}
	post, once := photoMsg(1), photoMsg(1)
	post.Post = true
	once.Media.(*tg.MessageMediaPhoto).TTLSeconds = 10
	for name, m := range map[string]*tg.Message{"no message": nil, "text": {ID: 1}, "channel post": post, "self-destructing": once} {
		if picLoc(m) != nil {
			t.Errorf("%s: must not be saved", name)
		}
	}
}

// A photo is saved when it arrives, and after a deletion and a restart it still opens, by click, Enter and menu.
func TestDeletedPhotoCanStillBeOpened(t *testing.T) {
	homeIn(t)
	dir, now := t.TempDir(), time.Now()
	j, err := openJournal(dir, 7, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	rec.file, _ = base64.StdEncoding.DecodeString(tinyWebp)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { j.savePics(ctx, tg.NewClient(rec)); close(done) }()
	j.loaded("u1", "", 0, []line{
		{id: 5, from: "Đạt", sender: "u1", text: "[photo]", at: now, msg: photoMsg(5)},
		{id: 6, text: "[photo]", out: true, at: now, msg: photoMsg(6)}, // ours
	}, 0, math.MaxInt)
	for i := 0; i < 200 && j.pic("u1", 5) == ""; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if j.pic("u1", 5) == "" || j.pic("u1", 6) != "" {
		t.Fatal("only the other person's photo is saved")
	}
	j.deleted("", []int{5})
	j.close()

	a := newActionModel(t)
	m := a.m()
	if m.jr, err = openJournal(dir, 7, time.Now); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.jr.close)
	m.cfg.previews, m.cfg.previewRows, m.cfg.previewCnt = true, 8, 8
	a.set(m)
	a.run(a.send(histMsg{mk: "u1", key: "u1", lines: m.jr.loaded("u1", "", 0, nil, 0, math.MaxInt)}))
	m = a.m()
	if ls := m.lines(); len(ls) != 1 || !ls[0].gone || ls[0].msg != nil {
		t.Fatalf("the deleted message is back from the journal: %+v", ls)
	}
	if th := m.thumbs[5]; th == nil || len(th.rows) == 0 {
		t.Fatal("its thumbnail is drawn when previews are on")
	}
	n := a.rec.count()
	for name, open := range map[string]func() tea.Cmd{
		"click": func() tea.Cmd {
			m := a.m()
			return a.send(tea.MouseMsg{X: m.side + 5, Y: m.msgY() + m.lineAt[0] + 1 - m.vp.YOffset, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		},
		"enter": func() tea.Cmd {
			m := a.m()
			m.browse, m.bsel = true, 0
			a.set(m)
			return a.send(tea.KeyMsg{Type: tea.KeyEnter})
		},
		"menu": func() tea.Cmd {
			m := a.m()
			for _, it := range m.menuFor(m.lines()[0]) {
				if it.label == "Xem ảnh" {
					return it.run(m)
				}
			}
			return nil
		},
	} {
		a.run(open())
		m := a.m()
		if m.viewer == nil || !strings.HasPrefix(m.viewer.path, dir) {
			t.Fatalf("%s should open the saved photo", name)
		}
		m.viewer = nil
		a.set(m)
	}
	if a.rec.count() != n {
		t.Fatal("nothing is asked from Telegram")
	}
}

func TestPrunePics(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	clock := func() time.Time { return now }
	j, _ := openJournal(dir, 7, clock)
	var ls []line
	for id := 1; id <= 4; id++ {
		ls = append(ls, line{id: id, from: "Đạt", text: "[photo]", at: now})
	}
	j.loaded("u1", "", 0, ls, 0, math.MaxInt)
	for id := 1; id <= 5; id++ { // 5 has no record
		p := j.picPath(jkey{"u1", id})
		if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, now, now.Add(time.Duration(id)*time.Minute))
	}
	part := j.picPath(jkey{"u1", 2}) + ".part"
	_ = os.WriteFile(part, nil, 0o600)
	if err := j.keepMsg("u1", 1); err != nil {
		t.Fatal(err)
	}
	have := func(j *journal) (s string) {
		for id := 1; id <= 5; id++ {
			if j.pic("u1", id) != "" {
				s += string(rune('0' + id))
			}
		}
		return
	}
	if err := j.prunePics(200); err != nil || have(j) != "134" || !fileMissing(part) {
		t.Fatalf("no record, broken and oldest go, the kept one stays: %q", have(j))
	}
	j.close()
	now = now.AddDate(0, 0, 8)
	j, _ = openJournal(dir, 7, clock)
	defer j.close()
	if have(j) != "1" {
		t.Fatalf("after the window only the kept one is left: %q", have(j))
	}
}
