package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

type countInvoker struct{ calls, offline atomic.Int32 }

func (c *countInvoker) Invoke(_ context.Context, in bin.Encoder, out bin.Decoder) error {
	c.calls.Add(1)
	if r, ok := in.(*tg.AccountUpdateStatusRequest); ok && r.Offline {
		c.offline.Add(1)
	}
	return nil
}

// A burst of requests ends in exactly one offline call, sent straight to the next invoker.
func TestOfflineAfter(t *testing.T) {
	next := &countInvoker{}
	inv := offlineAfter(20 * time.Millisecond)(next)
	for range 5 {
		_ = inv(context.Background(), &tg.MessagesGetDialogFiltersRequest{}, &tg.MessagesDialogFilters{})
	}
	time.Sleep(100 * time.Millisecond)
	if got := next.offline.Load(); got != 1 {
		t.Fatalf("offline calls = %d, want 1", got)
	}
	if got := next.calls.Load(); got != 6 {
		t.Fatalf("calls = %d, want 6 (5 requests + 1 offline)", got)
	}
}

// Ghost mode (the default) hides typing but still marks chats read.
func TestGhostHidesTypingOnly(t *testing.T) {
	m := model{cfg: config{ghost: true}, api: &tg.Client{}}
	c := &chat{key: "u1", peer: &tg.InputPeerUser{UserID: 1}}
	if m.typedCmd(c) != nil {
		t.Fatal("ghost mode must not send typing")
	}
	if m.readCmd(*c, 5) == nil {
		t.Fatal("ghost mode must still mark the chat read")
	}
}

// Opening a chat reads its reactions on the server even when none were counted here.
func TestReactReadWithoutLocalCount(t *testing.T) {
	m := model{api: &tg.Client{}}
	c := &chat{key: "u1", peer: &tg.InputPeerUser{UserID: 1}}
	if m.reactReadCmd(c) == nil {
		t.Fatal("reactReadCmd must ask the server even with c.reacts == 0")
	}
}
