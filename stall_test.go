package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/tg"
)

// A request for a file part that keeps timing out (seen as "create connection to DC n: context deadline
// exceeded" when the photo lives in another data centre) is retried by gotd without end: the download must
// give up by itself and say what the last answer was.
func TestFetchGivesUpWhenNothingArrives(t *testing.T) {
	old := stallFor
	defer func() { stallFor = old }()

	api := tg.NewClient(failing{fmt.Errorf("create connection to DC 4: %w", context.DeadlineExceeded)})
	path := filepath.Join(t.TempDir(), "p.jpg")
	var err error
	// The clock starts before the first request, and a busy machine may need longer than 50 ms to have an answer.
	for _, stallFor = range []time.Duration{50 * time.Millisecond, time.Second, 10 * time.Second} {
		done := make(chan error, 1)
		go func() {
			_, err := fetch(context.Background(), api, &tg.InputPhotoFileLocation{ID: 1, ThumbSize: "y"}, path)
			done <- err
		}()
		select {
		case err = <-done:
		case <-time.After(stallFor + 20*time.Second):
			t.Fatal("the download never gave up")
		}
		if m, _ := filepath.Glob(path + "*"); err == nil || len(m) != 0 {
			t.Fatalf("it gives up with an error and leaves nothing behind: %v %v", err, m)
		}
		if strings.Contains(err.Error(), "DC 4") {
			return
		}
	}
	t.Fatalf("want the stall error naming the last answer, got %v", err)
}

// The note of a photo being fetched must not outlive the download: it stayed in the title row after the
// viewer was closed, as if the picture were still on its way.
func TestPhotoNoteEndsWhenTheViewerOpens(t *testing.T) {
	var mm tea.Model = newTestModel(t)
	m := mm.(model)
	m.cur, m.note = "u1", "⬇ Đang tải ảnh…" // a chat is open: a picture of a closed chat is not shown
	mm, _ = m.Update(viewMsg{viewer{pic: picture{rows: []string{"██"}}, title: "t"}})
	if m = mm.(model); m.viewer == nil || m.note != "" {
		t.Fatalf("viewer %v, note %q", m.viewer != nil, m.note)
	}
}
