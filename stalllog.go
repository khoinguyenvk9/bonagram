package main

// The stall log: when the interface stops answering, where every goroutine is goes to a file in the config
// folder, because an app that hangs can only be quit and takes the reason with it.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	stallFile    = "stall.log"
	stallEvery   = time.Second     // how often the interface is asked
	stallAfter   = 2 * time.Second // without an answer for this long it is stuck
	stallFileMax = 1 << 20         // the log starts again above this
	stallStacks  = 1 << 20         // the most one report holds
	stallOver    = "interface answered again after"
	loadWait     = 5 * time.Second // for the commands that tell the load of the machine
)

// watchingVideo is set while mpv has the terminal: Bubble Tea's loop waits for it on purpose.
var watchingVideo atomic.Bool

// videoOver ends the pause of the stall watcher and turns mpv's result into a message.
func videoOver(err error) tea.Msg {
	watchingVideo.Store(false)
	if err != nil {
		return doneMsg{"phát video lỗi: " + err.Error(), true, nil}
	}
	return doneMsg{"", false, nil}
}

// beatMsg asks the event loop whether it is alive; answerBeat (its filter) closes back.
type beatMsg struct{ back chan struct{} }

func answerBeat(msg tea.Msg) tea.Msg {
	if b, ok := msg.(beatMsg); ok {
		close(b.back)
		return nil // not for the model: nothing is drawn again
	}
	return msg
}

type stallWatch struct {
	path         string
	every, after time.Duration
	send         func(tea.Msg)
}

func (w stallWatch) run(ctx context.Context) {
	for {
		slept := time.Now()
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.every):
		}
		// The watcher does nothing but wait: if even it comes back late, the whole app was not running.
		if late := time.Since(slept) - w.every; late > w.after {
			w.note(fmt.Sprintf("the whole app did not run for %.1f s (machine overloaded or asleep)\n%s", late.Seconds(), machineLoad(ctx)))
		}
		if watchingVideo.Load() {
			continue
		}
		asked, back := time.Now(), make(chan struct{})
		go w.send(beatMsg{back})
		select {
		case <-ctx.Done():
			return
		case <-back:
			continue
		case <-time.After(w.after):
		}
		stuck := !watchingVideo.Load() // a video may have started after the question
		if stuck {
			buf := make([]byte, stallStacks)
			w.note(fmt.Sprintf("interface stuck for %.1f s, version %s\n%s", time.Since(asked).Seconds(), version, buf[:runtime.Stack(buf, true)]))
			w.note(machineLoad(ctx)) // after the stacks: starting a program can take long on a busy machine
		}
		select {
		case <-ctx.Done():
			return
		case <-back:
			if stuck {
				w.note(fmt.Sprintf("%s %.1f s", stallOver, time.Since(asked).Seconds()))
			}
		}
	}
}

// note adds an entry to the log. A failure is ignored: there is nowhere to tell it while the app is stuck.
func (w stallWatch) note(text string) {
	mode := os.O_APPEND
	if st, err := os.Stat(w.path); err == nil && st.Size() > stallFileMax {
		mode = os.O_TRUNC
	}
	f, err := os.OpenFile(w.path, os.O_WRONLY|os.O_CREATE|mode, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "== %s %s\n", time.Now().Format(time.DateTime), strings.TrimSpace(text))
}

// machineLoad says how busy the machine is; what a system does not have is left out.
func machineLoad(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, loadWait)
	defer cancel()
	out := "load:"
	for _, c := range [][]string{{"uptime"}, {"sysctl", "-n", "vm.swapusage"}} {
		if b, err := exec.CommandContext(ctx, c[0], c[1:]...).Output(); err == nil {
			out += " " + strings.TrimSpace(string(b))
		}
	}
	return out
}
