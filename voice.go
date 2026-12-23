package main

// Voice messages play without leaving the app: Enter or a click downloads one into the cache and hands it to a
// player that opens no window. Ctrl+X, or closing the chat, stops it.

import (
	"context"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
)

// voicePlayers are tried in order; one that is not installed or cannot play the file (Ogg Opus: afplay only on
// a recent macOS) gives way to the next. A variable so tests decide.
var voicePlayers = [][]string{
	{"mpv", "--no-video", "--really-quiet"},
	{"afplay"},
	{"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet"},
}

type (
	voiceMsg struct { // a voice message is on disk: play it
		path, length string
		x            *xfer // its download, over now
	}
	voiceEnd struct {
		v   *voicePlay
		err error
	}
)

// voicePlay is the voice message being played.
type voicePlay struct {
	stop context.CancelFunc
	note string
}

// playVoice returns when the message is over or ctx is cancelled. When nothing here can play it, the system app
// for such files opens it.
func playVoice(ctx context.Context, path string) error {
	for _, p := range voicePlayers {
		bin, err := exec.LookPath(p[0])
		if err != nil {
			continue
		}
		err = exec.CommandContext(ctx, bin, append(p[1:len(p):len(p)], path)...).Run()
		if err == nil || ctx.Err() != nil {
			return nil
		}
	}
	return openURL(path)
}

func (m *model) onVoice(v voiceMsg) tea.Cmd {
	m.endXfer(v.x)
	if m.cur == "" { // the chat was closed while it loaded (as viewMsg)
		return nil
	}
	m.stopVoice()
	ctx, stop := context.WithCancel(m.ctx)
	p := &voicePlay{stop: stop, note: "▶ Đang phát tin thoại " + v.length}
	m.voice, m.note, m.err = p, p.note, ""
	return func() tea.Msg {
		defer stop()
		return voiceEnd{p, playVoice(ctx, v.path)}
	}
}

func (m *model) onVoiceEnd(e voiceEnd) {
	if m.voice == e.v {
		m.stopVoice()
	}
	if e.err != nil {
		m.err = "phát tin thoại lỗi: " + errText(e.err)
	}
}

// stopVoice says whether there was something to stop.
func (m *model) stopVoice() bool {
	if m.voice == nil {
		return false
	}
	m.voice.stop()
	if m.note == m.voice.note {
		m.note = ""
	}
	m.voice = nil
	return true
}
