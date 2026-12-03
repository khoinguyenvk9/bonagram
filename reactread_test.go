package main

import (
	"context"
	"testing"

	"github.com/gotd/td/tg"
)

// The server reads reactions in batches and answers offset > 0 while some are left: ask again until it is 0,
// or the badge comes back on the next start.
func TestReadReactionsUntilDone(t *testing.T) {
	rec := &recorder{offsets: []int{120, 20, 0}}
	if err := readReactions(context.Background(), tg.NewClient(rec), &tg.InputPeerUser{UserID: 1}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range rec.calls {
		if _, ok := c.(*tg.MessagesReadReactionsRequest); ok {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("messages.readReactions sent %d times, want 3", n)
	}
}
