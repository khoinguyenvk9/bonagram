package main

import (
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
)

// voiceModel has a voice message (id 8) open and plays with the given programs.
func voiceModel(t *testing.T, players [][]string) *actionModel {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	t.Setenv("HOME", t.TempDir()) // the cache folder
	t.Setenv("XDG_CACHE_HOME", "")
	old := voicePlayers
	t.Cleanup(func() { voicePlayers = old })
	voicePlayers = players
	a := newActionModel(t)
	msg := docMsg(8, "", "audio/ogg", 4, &tg.DocumentAttributeAudio{Voice: true, Duration: 12})
	a.rec.file = []byte("OggS")
	a.send(histMsg{mk: "u1", key: "u1", lines: []line{{id: 8, from: "Đạt", sender: "u1", text: mediaTag(msg.Media), at: time.Now(), msg: msg}}})
	return a
}

func sh(script string) []string { return []string{"sh", "-c", script, "sh"} } // the file is $1

func TestVoiceMessagePlaysInTheApp(t *testing.T) {
	heard := filepath.Join(t.TempDir(), "heard")
	a := voiceModel(t, [][]string{{"no-such-player-here"}, sh("exit 1"), sh(`cat "$1" > ` + heard)})
	if v := ansi.Strip(a.mm.View()); !strings.Contains(v, "nghe") || strings.Contains(v, "tải") {
		t.Fatalf("the card says what Enter does:\n%s", v)
	}
	opened := ""
	oldOpen := openURL
	t.Cleanup(func() { openURL = oldOpen })
	openURL = func(p string) error { opened = p; return nil }

	got := a.m().mediaCmdNow(a)
	play, ok := got.(voiceMsg)
	if !ok {
		t.Fatalf("a downloaded voice message is played: %T %+v", got, got)
	}
	if strings.Contains(play.path, "Downloads") {
		t.Fatalf("it is only listened to, it does not belong in Downloads: %s", play.path)
	}
	cmd := a.send(play)
	if a.m().voice == nil || !strings.Contains(a.m().note, "0:12") {
		t.Fatalf("playing is said: note %q", a.m().note)
	}
	if h := ansi.Strip(a.m().hints(100)); !strings.Contains(h, "dừng phát") {
		t.Fatalf("how to stop it: %q", h)
	}
	a.run(cmd) // a player that is not there and one that cannot play it are passed over
	if b, err := os.ReadFile(heard); err != nil || string(b) != "OggS" {
		t.Fatalf("played %q %v", b, err)
	}
	if a.m().voice != nil || a.m().note != "" || a.m().err != "" || opened != "" {
		t.Fatalf("over: voice %v note %q err %q opened %q", a.m().voice, a.m().note, a.m().err, opened)
	}

	voicePlayers = [][]string{sh("exit 1")} // nothing here can play it: the system app, as before
	a.run(a.send(play))
	if opened != play.path {
		t.Fatalf("opened %q", opened)
	}
}

func TestCtrlXStopsAVoiceMessage(t *testing.T) {
	a := voiceModel(t, [][]string{{"sleep", "30"}})
	voicePlayers = [][]string{sh("exec sleep 30")}
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip(err)
	}
	cmd := a.send(voiceMsg{path: "/x.ogg", length: "0:30"})
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	time.Sleep(50 * time.Millisecond)
	a.send(tea.KeyMsg{Type: tea.KeyCtrlX})
	select {
	case msg := <-done:
		a.send(msg)
	case <-time.After(5 * time.Second):
		t.Fatal("still playing")
	}
	if m := a.m(); m.voice != nil || m.note != "" || m.err != "" {
		t.Fatalf("stopped on purpose is no error: note %q err %q", m.note, m.err)
	}
}

// A second voice message takes over from the first; the end of the first must not silence the second.
func TestAnotherVoiceMessageTakesOver(t *testing.T) {
	a := voiceModel(t, [][]string{sh("exec sleep 30")})
	first := a.send(voiceMsg{path: "/1.ogg", length: "0:01"})
	done := make(chan tea.Msg, 1)
	go func() { done <- first() }()
	a.send(voiceMsg{path: "/2.ogg", length: "0:02"})
	select {
	case msg := <-done:
		a.send(msg)
	case <-time.After(5 * time.Second):
		t.Fatal("both play at once")
	}
	if m := a.m(); m.voice == nil || !strings.Contains(m.note, "0:02") {
		t.Fatalf("the second one plays on: note %q", m.note)
	}
	a.send(tea.KeyMsg{Type: tea.KeyCtrlX})
}

// mediaCmdNow downloads what the only message of the open chat carries and returns the answer.
func (m *model) mediaCmdNow(a *actionModel) tea.Msg {
	cmd := a.m2(func(m *model) tea.Cmd { return m.mediaCmd(m.lines()[0]) })
	if b, ok := cmd().(tea.BatchMsg); ok && len(b) > 0 {
		return b[0]()
	}
	return nil
}
