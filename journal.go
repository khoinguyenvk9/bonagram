package main

// A local record of the messages others sent, so the app can show what an edited message first said and keep
// messages that were deleted: Telegram keeps neither (an edit replaces the text on the server, a deletion only
// says which ids are gone). Only what the app saw while running is recorded: the text (caption plus media
// label) of messages that arrived or were loaded, from the last keepDays days, and their photos (pics.go).
//
// history.jsonl is append-only and pruned at start (older than keepDays, then oldest first down to
// journalMax). history-keep.jsonl holds what the user chose to keep ("Giữ mãi") and is never pruned; lines
// copied into it by hand are kept the same way. Both are JSON lines of jrec, mode 0600.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const journalMax = 10 << 20 // bytes of history.jsonl kept at start

type jrec struct {
	K  string `json:"k"`           // chat key
	ID int    `json:"id"`          // message id
	T  int64  `json:"t"`           // message date (unix)
	F  string `json:"f,omitempty"` // author name
	S  string `json:"s,omitempty"` // author peer key
	P  int    `json:"p,omitempty"` // forum topic
	X  string `json:"x,omitempty"` // text as first seen
	D  bool   `json:"d,omitempty"` // a deletion: the message K/ID was deleted
}

type jkey struct {
	k  string
	id int
}

type jent struct {
	off  int64  // where the record starts in its file
	kept bool   // the record is in history-keep.jsonl
	sum  uint64 // hash of the text first seen
}

type journal struct {
	mu   sync.Mutex
	dir  string
	keep int64 // seconds a message is recorded and kept
	f    *os.File
	size int64
	seen map[jkey]jent
	gone map[jkey]jrec // deleted messages, whole
	now  func() time.Time
	pics chan picJob // pictures to download (pics.go)
}

func sum(s string) uint64 { h := fnv.New64a(); _, _ = io.WriteString(h, s); return h.Sum64() }

// openJournal reads both files, prunes history.jsonl and opens it for appending; nil when days is 0.
func openJournal(dir string, days int, now func() time.Time) (*journal, error) {
	if days <= 0 {
		return nil, nil
	}
	j := &journal{dir: dir, keep: int64(days) * 86400, seen: map[jkey]jent{}, gone: map[jkey]jrec{}, now: now, pics: make(chan picJob, 256)}
	recs := map[jkey]jrec{}
	var dels []jkey
	index := func(r jrec, off int64, kept bool) {
		k := jkey{r.K, r.ID}
		if r.D {
			dels = append(dels, k)
			return
		}
		if _, ok := j.seen[k]; !ok {
			j.seen[k] = jent{off, kept, sum(r.X)}
			recs[k] = r
		}
	}
	_ = eachLine(filepath.Join(dir, "history-keep.jsonl"), func(r jrec, off int64, _ []byte) { index(r, off, true) })

	cut := now().Unix() - j.keep
	var lines [][]byte
	_ = eachLine(j.path(), func(r jrec, _ int64, raw []byte) {
		if r.T >= cut && (r.D || !j.seen[jkey{r.K, r.ID}].kept) {
			lines = append(lines, append([]byte(nil), raw...))
		}
	})
	total := 0
	for _, l := range lines {
		total += len(l)
	}
	for total > journalMax && len(lines) > 0 { // oldest first
		total -= len(lines[0])
		lines = lines[1:]
	}
	tmp := j.path() + ".tmp"
	if err := os.WriteFile(tmp, bytes.Join(lines, nil), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, j.path()); err != nil {
		return nil, err
	}
	var off int64
	for _, l := range lines {
		var r jrec
		if json.Unmarshal(l, &r) == nil {
			index(r, off, false)
		}
		off += int64(len(l))
	}
	for _, k := range dels {
		if r, ok := recs[k]; ok {
			j.gone[k] = r
		}
	}
	if err := j.prunePics(picsMax); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(j.path(), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	j.f, j.size = f, off
	return j, nil
}

// close releases the file (Windows cannot replace a file that is open, as the next openJournal does).
func (j *journal) close() {
	if j != nil {
		_ = j.f.Close()
	}
}

func (j *journal) path() string { return filepath.Join(j.dir, "history.jsonl") }

// eachLine calls fn with every record of a JSON-lines file, its offset and its raw bytes (newline included).
func eachLine(path string, fn func(r jrec, off int64, raw []byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	var off int64
	for {
		raw, err := br.ReadBytes('\n')
		if len(raw) > 0 && raw[len(raw)-1] == '\n' { // a torn last line (crash mid-write) is skipped
			var r jrec
			if json.Unmarshal(raw, &r) == nil && r.K != "" {
				fn(r, off, raw)
			}
		}
		off += int64(len(raw))
		if err != nil {
			return nil
		}
	}
}

func (j *journal) write(rs []jrec) (offs []int64) {
	var buf bytes.Buffer
	for _, r := range rs {
		offs = append(offs, j.size+int64(buf.Len()))
		b, _ := json.Marshal(r)
		buf.Write(append(b, '\n'))
	}
	if n, err := j.f.Write(buf.Bytes()); err == nil {
		j.size += int64(n)
	} else {
		return nil
	}
	return offs
}

// loaded records the lines of a chat that are new to the journal (not ours, not older than the keep window)
// and returns them with the deleted messages of that chat between ids lo and hi (exclusive) put back in.
func (j *journal) loaded(key, self string, topic int, ls []line, lo, hi int) []line {
	if j == nil || key == self {
		return ls
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	cut := j.now().Unix() - j.keep
	var rs []jrec
	for _, l := range ls {
		if l.id == 0 || l.out || l.event || l.gone || l.at.Unix() < cut {
			continue
		}
		j.queuePic(key, l)
		if _, ok := j.seen[jkey{key, l.id}]; ok {
			continue
		}
		rs = append(rs, jrec{K: key, ID: l.id, T: l.at.Unix(), F: l.from, S: l.sender, P: l.topic, X: l.text})
	}
	for i, off := range j.write(rs) {
		j.seen[jkey{key, rs[i].ID}] = jent{off: off, sum: sum(rs[i].X)}
	}
	have := map[int]bool{}
	for _, l := range ls {
		have[l.id] = true
	}
	n := len(ls)
	for k, r := range j.gone {
		if k.k == key && k.id > lo && k.id < hi && !have[k.id] && (topic == 0 || r.P == topic) {
			ls = append(ls, line{id: r.ID, from: r.F, sender: r.S, at: time.Unix(r.T, 0), topic: r.P, text: r.X, gone: true})
		}
	}
	if len(ls) > n {
		sort.SliceStable(ls, func(a, b int) bool { return ls[a].id < ls[b].id })
	}
	return ls
}

// around is loaded for a stretch found by a search or a jump: deleted messages go back only inside it.
func (j *journal) around(key, self string, topic int, ls []line) []line {
	if len(ls) == 0 {
		return ls
	}
	return j.loaded(key, self, topic, ls, ls[0].id, ls[len(ls)-1].id+1)
}

// deleted records that messages were deleted. key is "" for private chats and basic groups: their ids are
// numbered per account, so the id alone names the message.
func (j *journal) deleted(key string, ids []int) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	want := map[int]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var rs []jrec
	var ks []jkey
	for k, e := range j.seen {
		if !want[k.id] || (key != "" && k.k != key) || (key == "" && k.k[0] == 'c') {
			continue
		}
		if _, done := j.gone[k]; done {
			continue
		}
		if r, ok := j.read(e); ok {
			ks, rs = append(ks, k), append(rs, jrec{K: k.k, ID: k.id, T: r.T, D: true})
			j.gone[k] = r
		}
	}
	j.write(rs)
}

// orig is what message l of chat key said when first seen, when that differs from its text now.
func (j *journal) orig(key string, l line) (string, bool) {
	if j == nil {
		return "", false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.seen[jkey{key, l.id}]
	if !ok || e.sum == sum(l.text) {
		return "", false
	}
	r, ok := j.read(e)
	return r.X, ok && r.X != l.text && oldLabels.Replace(r.X) != l.text
}

// oldLabels turns the English media labels of records written before they were translated into the
// current ones, so a media message is not taken for an edited one.
// shortcut: compares whole texts only, can go once no record older than the change is left (BONAGRAM_KEEP days).
var oldLabels = strings.NewReplacer("[photo]", "[ảnh]", "[file]", "[tệp]", "[voice]", "[tin thoại]", "[audio]", "[âm thanh]",
	"[live location]", "[vị trí trực tiếp]", "[location]", "[vị trí]", "[contact]", "[danh bạ]", "[poll]", "[bình chọn]", "[media]", "[đính kèm]")

// canKeep: the message is recorded and not kept yet.
func (j *journal) canKeep(key string, id int) bool {
	if j == nil {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.seen[jkey{key, id}]
	return ok && !e.kept
}

// keepMsg copies a message's record (and its deletion) into history-keep.jsonl, which is never pruned.
func (j *journal) keepMsg(key string, id int) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	k := jkey{key, id}
	e, ok := j.seen[k]
	if !ok || e.kept {
		return nil
	}
	r, ok := j.read(e)
	if !ok {
		return io.ErrUnexpectedEOF
	}
	rs := []jrec{r}
	if _, del := j.gone[k]; del {
		rs = append(rs, jrec{K: key, ID: id, T: r.T, D: true})
	}
	kf, err := os.OpenFile(filepath.Join(j.dir, "history-keep.jsonl"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer kf.Close()
	st, err := kf.Stat()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, r := range rs {
		b, _ := json.Marshal(r)
		buf.Write(append(b, '\n'))
	}
	if _, err := kf.Write(buf.Bytes()); err != nil {
		return err
	}
	j.seen[k] = jent{off: st.Size(), kept: true, sum: e.sum}
	return nil
}

// read loads the record an entry points to. Called with mu held.
func (j *journal) read(e jent) (jrec, bool) {
	f := j.f
	if e.kept {
		kf, err := os.Open(filepath.Join(j.dir, "history-keep.jsonl"))
		if err != nil {
			return jrec{}, false
		}
		defer kf.Close()
		f = kf
	}
	raw, _ := bufio.NewReader(io.NewSectionReader(f, e.off, 1<<20)).ReadBytes('\n')
	var r jrec
	return r, json.Unmarshal(raw, &r) == nil && r.K != ""
}
