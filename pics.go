package main

// Pictures of the message journal: the photos others send are downloaded as soon as they are seen, because once
// a message is deleted Telegram may no longer hand its photo out. One JPEG per message in history-pics/, named
// after it (<chat key>-<message id>.jpg), so the journal needs no extra field. They live as long as their record.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

const picsMax = 200 << 20 // bytes of history-pics/ kept at start

type picJob struct {
	path string
	loc  tg.InputFileLocationClass
}

func (j *journal) picsDir() string { return filepath.Join(j.dir, "history-pics") }

func (j *journal) picPath(k jkey) string {
	return filepath.Join(j.picsDir(), fmt.Sprintf("%s-%d.jpg", k.k, k.id))
}

// pic is the saved picture of a message, "" when there is none.
func (j *journal) pic(key string, id int) string {
	if j == nil || id == 0 {
		return ""
	}
	if p := j.picPath(jkey{key, id}); !fileMissing(p) {
		return p
	}
	return ""
}

// picLoc is what to download for m: its photo (1280 px, not the 2560 px copy), or the server's thumbnail of a
// picture sent as a file. Nil for channel posts (many, rarely deleted) and self-destructing photos.
func picLoc(m *tg.Message) tg.InputFileLocationClass {
	if m == nil || m.Post {
		return nil
	}
	if p, ok := photoOf(m); ok {
		if mm, _ := m.Media.(*tg.MessageMediaPhoto); mm == nil || mm.TTLSeconds != 0 {
			return nil
		}
		typ := pickSize(p, false)
		if slices.ContainsFunc(p.Sizes, func(s tg.PhotoSizeClass) bool { return s.GetType() == "y" }) {
			typ = "y"
		}
		if typ == "" {
			return nil
		}
		return &tg.InputPhotoFileLocation{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference, ThumbSize: typ}
	}
	if d, typ, ok := imageDocOf(m); ok {
		return &tg.InputDocumentFileLocation{ID: d.ID, AccessHash: d.AccessHash, FileReference: d.FileReference, ThumbSize: typ}
	}
	return nil
}

// queuePic asks savePics for the picture of l when it is not there yet. It never blocks: what does not fit in
// the queue is asked for again the next time the chat is loaded.
func (j *journal) queuePic(key string, l line) {
	loc := picLoc(l.msg)
	if loc == nil || j.pic(key, l.id) != "" {
		return
	}
	select {
	case j.pics <- picJob{j.picPath(jkey{key, l.id}), loc}:
	default:
	}
}

// savePics downloads the queued pictures one at a time until ctx ends. A failed one is left out.
func (j *journal) savePics(ctx context.Context, api *tg.Client) {
	if j == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case p := <-j.pics:
			c, cancel := context.WithTimeout(ctx, time.Minute)
			_, _ = fetch(c, api, p.loc, p.path)
			cancel()
		}
	}
}

// prunePics removes the pictures whose message is no longer recorded (and broken downloads), then the oldest
// ones until the folder is under limit; those of messages kept for good always stay.
func (j *journal) prunePics(limit int64) error {
	if err := os.MkdirAll(j.picsDir(), 0o700); err != nil {
		return err
	}
	es, err := os.ReadDir(j.picsDir())
	if err != nil {
		return err
	}
	var old []os.FileInfo
	var total int64
	for _, e := range es {
		key, id, _ := strings.Cut(strings.TrimSuffix(e.Name(), ".jpg"), "-")
		n, _ := strconv.Atoi(id) // 0 for a .part file: never recorded
		ent, ok := j.seen[jkey{key, n}]
		if !ok {
			_ = os.Remove(filepath.Join(j.picsDir(), e.Name()))
			continue
		}
		if fi, err := e.Info(); err == nil && !ent.kept {
			old, total = append(old, fi), total+fi.Size()
		}
	}
	sort.Slice(old, func(a, b int) bool { return old[a].ModTime().Before(old[b].ModTime()) })
	for _, fi := range old {
		if total <= limit {
			break
		}
		if os.Remove(filepath.Join(j.picsDir(), fi.Name())) == nil {
			total -= fi.Size()
		}
	}
	return nil
}

// savedPic is the saved picture of a deleted message of the open chat, "" when there is none.
func (m *model) savedPic(l line) string {
	if !l.gone {
		return ""
	}
	return m.jr.pic(m.cur, l.id)
}

// hasPhoto says whether l has a picture the viewer can open.
func (m *model) hasPhoto(l line) bool {
	_, ok := photoOf(l.msg)
	return ok || m.savedPic(l) != ""
}
