package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type blockMsg struct{ d time.Duration }

// stuckUI is a program whose Update can be made to block.
type stuckUI struct{}

func (stuckUI) Init() tea.Cmd { return nil }
func (stuckUI) View() string  { return "" }
func (s stuckUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if b, ok := msg.(blockMsg); ok {
		blockedHere(b.d)
	}
	return s, nil
}

//go:noinline
func blockedHere(d time.Duration) { time.Sleep(d) }

// watched runs a real event loop with a fast stall watcher; it returns the program and the log's path.
func watched(t *testing.T) (*tea.Program, string) {
	path := filepath.Join(t.TempDir(), stallFile)
	ctx, cancel := context.WithCancel(context.Background())
	p := tea.NewProgram(stuckUI{}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutSignalHandler(),
		tea.WithContext(ctx), tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg { return answerBeat(msg) }))
	ran, watch := make(chan struct{}), make(chan struct{})
	go func() { defer close(ran); _, _ = p.Run() }()
	go func() {
		defer close(watch)
		stallWatch{path: path, every: 10 * time.Millisecond, after: 150 * time.Millisecond, send: p.Send}.run(ctx)
	}()
	t.Cleanup(func() { cancel(); <-ran; <-watch; watchingVideo.Store(false) })
	p.Send(nil) // returns once the loop reads messages
	return p, path
}

func readLog(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func waitLog(t *testing.T, path, want string) string {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if s := readLog(path); strings.Contains(s, want) {
			return s
		}
	}
	t.Fatalf("%q never appeared in the log:\n%s", want, readLog(path))
	return ""
}

func TestStallIsWrittenDown(t *testing.T) {
	p, path := watched(t)
	time.Sleep(300 * time.Millisecond)
	if s := readLog(path); s != "" {
		t.Fatalf("an interface that answers leaves no file:\n%s", s)
	}
	p.Send(blockMsg{600 * time.Millisecond})
	s := waitLog(t, path, "blockedHere") // written while it is still stuck: the user may have to kill the app
	if strings.Contains(s, stallOver) {
		t.Fatalf("the place is written before the interface is back:\n%s", s)
	}
	waitLog(t, path, stallOver)
	if st, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("only the user can read it: %v %v", st, err)
	}
	p.Send(blockMsg{400 * time.Millisecond})
	for end := time.Now().Add(10 * time.Second); strings.Count(readLog(path), stallOver) < 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("a second stall is added after the first:\n%s", readLog(path))
		}
	}
}

func TestVideoInTheTerminalIsNoStall(t *testing.T) {
	p, path := watched(t)
	watchingVideo.Store(true) // mpv has the terminal and Bubble Tea waits for it
	p.Send(blockMsg{500 * time.Millisecond})
	p.Send(nil) // the loop is back
	if s := readLog(path); s != "" {
		t.Fatalf("watching a video is not a stall:\n%s", s)
	}
	watchingVideo.Store(false)
	p.Send(blockMsg{500 * time.Millisecond})
	waitLog(t, path, "blockedHere")
}

func TestVideoStartedAfterTheQuestionIsNoStall(t *testing.T) {
	path := filepath.Join(t.TempDir(), stallFile)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); watchingVideo.Store(false) })
	answered := make(chan struct{})
	w := stallWatch{path: path, every: time.Millisecond, after: 30 * time.Millisecond, send: func(msg tea.Msg) {
		if !watchingVideo.Swap(true) { // the loop reached mpv before this question
			time.Sleep(100 * time.Millisecond)
			answerBeat(msg)
			close(answered)
		}
	}}
	done := make(chan struct{})
	go func() { defer close(done); w.run(ctx) }()
	<-answered
	cancel()
	<-done
	if s := readLog(path); strings.Contains(s, "stuck") {
		t.Fatalf("watching a video is not a stall:\n%s", s)
	}
}

func TestPlayingAVideoPausesTheWatcher(t *testing.T) {
	a := newActionModel(t)
	t.Cleanup(func() { watchingVideo.Store(false) })
	a.send(playMsg{path: "a.mp4"})
	if !watchingVideo.Load() {
		t.Fatal("the watcher must know that mpv has the terminal")
	}
	if videoOver(nil); watchingVideo.Load() {
		t.Fatal("and that it is over")
	}
}

func TestStallLogStaysSmall(t *testing.T) {
	path := filepath.Join(t.TempDir(), stallFile)
	if err := os.WriteFile(path, make([]byte, stallFileMax+1), 0o600); err != nil {
		t.Fatal(err)
	}
	w := stallWatch{path: path}
	w.note("mới")
	if s := readLog(path); len(s) > 200 || !strings.Contains(s, "mới") {
		t.Fatalf("a full log starts again with the new entry: %d bytes", len(s))
	}
	w.note("nữa")
	if s := readLog(path); !strings.Contains(s, "mới") || !strings.Contains(s, "nữa") {
		t.Fatalf("a log with room is added to: %q", s)
	}
}
