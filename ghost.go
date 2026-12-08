package main

import (
	"context"
	"sync"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// offlineAfter keeps the account shown offline: gotd never sends account.updateStatus, but the server may
// still show a user online after their requests (sending a message), so a quiet moment `d` after any request
// we tell it account.updateStatus(offline=true). The call goes to `next`, so it does not trigger itself.
func offlineAfter(d time.Duration) telegram.MiddlewareFunc {
	return func(next tg.Invoker) telegram.InvokeFunc {
		var (
			mu sync.Mutex
			t  *time.Timer
		)
		off := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = tg.NewClient(next).AccountUpdateStatus(ctx, true) // best effort: errors before login are expected
		}
		return func(ctx context.Context, in bin.Encoder, out bin.Decoder) error {
			err := next.Invoke(ctx, in, out)
			mu.Lock()
			if t == nil {
				t = time.AfterFunc(d, off)
			} else {
				t.Reset(d)
			}
			mu.Unlock()
			return err
		}
	}
}
