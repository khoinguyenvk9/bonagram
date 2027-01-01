package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func docMsg(id int, name, mime string, size int64, attrs ...tg.DocumentAttributeClass) *tg.Message {
	if name != "" {
		attrs = append(attrs, &tg.DocumentAttributeFilename{FileName: name})
	}
	return &tg.Message{ID: id, Media: &tg.MessageMediaDocument{Document: &tg.Document{
		ID: int64(id), MimeType: mime, Size: size, Attributes: attrs}}}
}

func TestMediaTagsSayWhatTheyAre(t *testing.T) {
	for _, c := range []struct {
		media tg.MessageMediaClass
		want  string
	}{
		{docMsg(1, "báo cáo.pdf", "application/pdf", 2400000).Media, "[tệp] báo cáo.pdf · 2.3 MB"},
		{docMsg(1, "a.zip", "application/zip", 500).Media, "[tệp] a.zip · 500 B"},
		{docMsg(1, "", "application/x-foo", 0).Media, "[tệp] file.bin (application/x-foo)"},
		{docMsg(1, "v.mp4", "video/mp4", 5<<20, &tg.DocumentAttributeVideo{Duration: 34}).Media, "[video] v.mp4 0:34 · 5.0 MB"},
		{docMsg(1, "", "audio/ogg", 9000, &tg.DocumentAttributeAudio{Voice: true, Duration: 12}).Media, "[tin thoại] 0:12 · 8.8 KB"},
		{docMsg(1, "", "image/webp", 9000, &tg.DocumentAttributeSticker{Alt: "😀"}).Media, "[sticker] 😀"},
		{&tg.MessageMediaWebPage{}, ""},
		{&tg.MessageMediaGeo{Geo: &tg.GeoPoint{Lat: 10.77, Long: 106.69}}, "[vị trí] 10.77000, 106.69000"},
		{&tg.MessageMediaContact{FirstName: "An", PhoneNumber: "+84123"}, "[danh bạ] An  +84123"},
	} {
		got := strings.Join(strings.Fields(mediaTag(c.media)), " ")
		if want := strings.Join(strings.Fields(c.want), " "); got != want {
			t.Errorf("%T: got %q want %q", c.media, got, want)
		}
	}
}

func homeIn(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CACHE_HOME", "LOCALAPPDATA"} {
		t.Setenv(k, home)
	}
	return home
}

// fileModel has one message with a file, selected.
func fileModel(t *testing.T, msg *tg.Message) *actionModel {
	t.Helper()
	a := newActionModel(t)
	a.rec.file = []byte("12345")
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: msg.ID, from: "Đạt", sender: "u1", text: mediaTag(msg.Media), at: time.Now(), msg: msg}}})
	m := a.m()
	m.bsel = 0
	a.set(m)
	return a
}

func TestDownloadFileSavesToDownloadsAndOpens(t *testing.T) {
	home := homeIn(t)
	var opened, revealed string
	oldO, oldR := openURL, revealFile
	openURL, revealFile = func(p string) error { opened = p; return nil }, func(p string) error { revealed = p; return nil }
	defer func() { openURL, revealFile = oldO, oldR }()

	a := fileModel(t, docMsg(7, "báo cáo.pdf", "application/pdf", 5))
	a.run(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
	want := filepath.Join(home, "Downloads", "báo cáo.pdf")
	if b, err := os.ReadFile(want); err != nil || string(b) != "12345" {
		t.Fatalf("the file should be in Downloads: %v %q", err, b)
	}
	if opened != want || revealed != "" || a.m().err != "" || a.m().note != "" {
		t.Fatalf("opened=%q revealed=%q err=%q note=%q", opened, revealed, a.m().err, a.m().note)
	}
	// a type that is not known to be harmless is shown in the file manager, never run
	opened = ""
	b := fileModel(t, docMsg(8, "run.sh", "application/x-sh", 5))
	b.run(b.send(tea.KeyMsg{Type: tea.KeyEnter}))
	if opened != "" || revealed != filepath.Join(home, "Downloads", "run.sh") {
		t.Fatalf("opened=%q revealed=%q", opened, revealed)
	}
	// the same name with other content does not overwrite
	if got := savePath(filepath.Join(home, "Downloads"), "run.sh", 99); got != filepath.Join(home, "Downloads", "run (1).sh") {
		t.Fatalf("save path: %q", got)
	}
}

func TestDownloadErrorsStayOnScreen(t *testing.T) {
	homeIn(t)
	a := fileModel(t, docMsg(7, "a.zip", "application/zip", 5))
	a.rec.fileErrs = []error{tgerr.New(400, "FILE_PARTS_INVALID")}
	a.run(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
	if e := a.m().err; !strings.Contains(e, "tải tệp lỗi") || !strings.Contains(e, "FILE_PARTS_INVALID") {
		t.Fatalf("the error should stay: %q", e)
	}
	// a short file is an error, not a silent half download
	b := fileModel(t, docMsg(9, "b.zip", "application/zip", 99))
	b.run(b.send(tea.KeyMsg{Type: tea.KeyEnter}))
	if e := b.m().err; !strings.Contains(e, "thiếu") {
		t.Fatalf("a short download: %q", e)
	}
}

func TestDownloadRetriesWithFreshFileReference(t *testing.T) {
	homeIn(t)
	oldO := openURL
	openURL = func(string) error { return nil }
	defer func() { openURL = oldO }()
	msg := docMsg(7, "a.pdf", "application/pdf", 5)
	a := fileModel(t, msg)
	a.rec.fileErrs = []error{tgerr.New(400, "FILE_REFERENCE_EXPIRED")}
	fresh := docMsg(7, "a.pdf", "application/pdf", 5)
	fresh.FromID, fresh.PeerID = &tg.PeerUser{UserID: 1}, &tg.PeerUser{UserID: 1}
	a.rec.msgs = []tg.MessageClass{fresh}
	a.rec.users = []tg.UserClass{&tg.User{ID: 1, FirstName: "Đạt"}}
	a.run(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
	if a.m().err != "" {
		t.Fatalf("after reading the message again the file should download: %q", a.m().err)
	}
}

func TestClickOnFileDoesNotDownload(t *testing.T) {
	homeIn(t)
	a := fileModel(t, docMsg(7, "big.zip", "application/zip", 5<<30))
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	m := a.m()
	n := a.rec.count()
	clickAt(a.send, m.side+5, m.msgY()+m.lineAt[0]-m.vp.YOffset)
	if a.rec.count() != n || !strings.Contains(a.m().toast, "Enter để tải big.zip (5.0 GB)") {
		t.Fatalf("a click must only select; requests %d→%d toast=%q", n, a.rec.count(), a.m().toast)
	}
}

func TestFileIsDrawnAsACard(t *testing.T) {
	msg := docMsg(7, "Báo cáo quý 3.pdf", "application/pdf", 2400000)
	rows := fileCard(msg, 50)
	if len(rows) != 1 || ansi.StringWidth(rows[0]) > 50 {
		t.Fatalf("a card is one row within the width, got %d", len(rows))
	}
	w := ansi.StringWidth(rows[0])
	for _, r := range rows {
		if ansi.StringWidth(r) != w {
			t.Fatalf("every row of a card has the same width: %q", ansi.Strip(strings.Join(rows, "\n")))
		}
	}
	text := ansi.Strip(strings.Join(rows, "\n"))
	for _, want := range []string{"PDF", "Báo cáo quý 3.pdf", "2.3 MB", "tải"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if fileCard(&tg.Message{}, 50) != nil || fileCard(docMsg(1, "", "image/webp", 5, &tg.DocumentAttributeSticker{Alt: "😀"}), 50) != nil {
		t.Fatal("only files get a card")
	}
	// in the message view the card replaces the one-line label
	a := fileModel(t, msg)
	v := plainView(a.m())
	if !strings.Contains(v, " PDF ") || !strings.Contains(v, "Báo cáo quý 3.pdf") || strings.Contains(v, "[tệp]") {
		t.Fatalf("the view should show the card:\n%s", v)
	}
}

func TestImageDocOf(t *testing.T) {
	thumbs := []tg.PhotoSizeClass{&tg.PhotoStrippedSize{Type: "i"}, &tg.PhotoSize{Type: "s", W: 90, H: 60}, &tg.PhotoSize{Type: "m", W: 320, H: 213}}
	doc := func(mime string, thumbs []tg.PhotoSizeClass, attrs ...tg.DocumentAttributeClass) *tg.Message {
		return &tg.Message{Media: &tg.MessageMediaDocument{Document: &tg.Document{ID: 1, MimeType: mime, Thumbs: thumbs, Attributes: attrs}}}
	}
	if d, typ, ok := imageDocOf(doc("image/jpeg", thumbs, &tg.DocumentAttributeFilename{FileName: "a.jpg"})); !ok || d == nil || typ != "m" {
		t.Fatalf("picture sent as a file: got %v %q", ok, typ)
	}
	if _, typ, ok := imageDocOf(doc("image/png", thumbs[:2])); !ok || typ != "s" {
		t.Fatalf("no m thumbnail: want the largest, got %v %q", ok, typ)
	}
	for name, m := range map[string]*tg.Message{
		"no thumbnail":  doc("image/jpeg", nil),
		"only stripped": doc("image/jpeg", thumbs[:1]),
		"pdf":           doc("application/pdf", thumbs),
		"sticker":       doc("image/webp", thumbs, &tg.DocumentAttributeSticker{Alt: "x"}),
		"gif":           doc("image/gif", thumbs, &tg.DocumentAttributeAnimated{}),
		"photo":         {Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{}}},
		"no media":      {},
		"nil":           nil,
		"empty doc":     {Media: &tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}},
	} {
		if _, _, ok := imageDocOf(m); ok {
			t.Errorf("%s: must not be a picture file", name)
		}
	}
}

// A download shows its progress and Ctrl+X stops it: a notice, not an error, and no half file left behind.
func TestDownloadProgressAndCancel(t *testing.T) {
	home := homeIn(t)
	a := fileModel(t, docMsg(7, "big.zip", "application/zip", 5))
	cmd := a.send(tea.KeyMsg{Type: tea.KeyEnter})
	m := a.m()
	if len(m.xfers) != 1 || !m.xfers[0].down {
		t.Fatalf("no download shown: %v", m.xfers)
	}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "Đang tải big.zip") || !strings.Contains(v, "huỷ tải") {
		t.Fatalf("progress or Ctrl+X hint missing:\n%s", v)
	}
	p := m.xfers[0]
	p.got(2, 5)
	if got := p.text(); !strings.Contains(got, "40%") {
		t.Fatalf("progress: %q", got)
	}
	a.send(tea.KeyMsg{Type: tea.KeyCtrlX})
	if !p.stopped || !strings.Contains(a.m().note, "Đang huỷ tải") {
		t.Fatalf("Ctrl+X: %q", a.m().note)
	}
	a.run(cmd) // the download now runs in a cancelled context
	m = a.m()
	if m.err != "" || len(m.xfers) != 0 || !strings.Contains(m.toast, "Đã huỷ tải big.zip") {
		t.Fatalf("after cancel: err=%q toast=%q xfers=%d", m.err, m.toast, len(m.xfers))
	}
	if left, _ := filepath.Glob(filepath.Join(home, "Downloads", "big.zip*")); len(left) != 0 {
		t.Fatalf("a cancelled download leaves nothing: %v", left)
	}
}

// hugeWebP is a whole WebP picture of one colour: w x h pixels in 30 bytes.
func hugeWebP(w, h int) []byte {
	var bits uint64
	var n uint
	var data []byte
	put := func(v, width int) {
		bits |= uint64(v) << n
		for n += uint(width); n >= 8; n -= 8 {
			data, bits = append(data, byte(bits)), bits>>8
		}
	}
	put(0x2f, 8) // VP8L: magic, size, alpha, version, then no transform, no colour cache, no meta codes
	put(w-1, 14)
	put(h-1, 14)
	put(1, 1)
	put(0, 3+3)
	for range 5 { // five codes of one symbol each, which take no bits per pixel
		put(1, 4)
	}
	put(0, 8)
	size := func(n int) string { return string([]byte{byte(n), byte(n >> 8), 0, 0}) }
	body := "WEBPVP8L" + size(len(data)) + string(data) + strings.Repeat("\x00", len(data)%2)
	return []byte("RIFF" + size(len(body)) + body)
}

// A sticker is drawn as soon as its chat is open: one that claims a huge size must not be decoded.
func TestHugePicturesAreNotDecoded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.webp")
	write := func(w, h int) {
		t.Helper()
		if err := os.WriteFile(path, hugeWebP(w, h), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(8192, 8192)
	if _, err := renderImage(path, 12, 6); err == nil || !strings.Contains(err.Error(), "quá lớn") {
		t.Errorf("a preview: %v", err)
	}
	if _, err := renderViewerImage(path, 80, 24); err == nil || !strings.Contains(err.Error(), "quá lớn") {
		t.Errorf("the viewer: %v", err)
	}
	write(512, 512)
	if _, err := renderImage(path, 12, 6); err != nil {
		t.Errorf("a normal sticker: %v", err)
	}
	d, _ := docOf(docMsg(1, "", "image/webp", stickerBytes+1, &tg.DocumentAttributeSticker{}))
	homeIn(t)
	if _, err := downloadSticker(context.Background(), tg.NewClient(&recorder{file: []byte("12345")}), d); err == nil {
		t.Error("a sticker of several MB should not be fetched")
	}
}

// A received file carries the mark browsers put on downloads, so the system checks it before it runs; a file of
// the user's own that is taken for it (same name and size) stays as it was.
func TestReceivedFilesAreMarked(t *testing.T) {
	var mark func(path string) string
	switch runtime.GOOS {
	case "darwin":
		mark = func(p string) string {
			b, _ := exec.Command("/usr/bin/xattr", "-p", "com.apple.quarantine", p).Output()
			return string(b)
		}
	case "windows":
		mark = func(p string) string { b, _ := os.ReadFile(p + ":Zone.Identifier"); return string(b) }
	default:
		t.Skip("no such mark on this system")
	}
	dir := filepath.Join(homeIn(t), "Downloads")
	old := revealFile
	revealFile = func(string) error { return nil }
	defer func() { revealFile = old }()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "own.sh"), []byte("54321"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"run.sh", "own.sh"} {
		a := fileModel(t, docMsg(7+i, name, "application/x-sh", 5))
		a.run(a.send(tea.KeyMsg{Type: tea.KeyEnter}))
		if e := a.m().err; e != "" {
			t.Fatalf("%s: %s", name, e)
		}
	}
	if mark(filepath.Join(dir, "run.sh")) == "" {
		t.Error("a received file has no mark")
	}
	if got := mark(filepath.Join(dir, "own.sh")); got != "" {
		t.Errorf("the user's own file was marked: %q", got)
	}
}
