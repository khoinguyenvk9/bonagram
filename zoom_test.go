package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestZoomRectStaysInsideTheImage(t *testing.T) {
	b := image.Rect(0, 0, 400, 200)
	for _, c := range []struct {
		zoom   int
		cx, cy float64
		want   image.Rectangle
	}{
		{1, 0.5, 0.5, b},
		{2, 0.5, 0.5, image.Rect(100, 50, 300, 150)},
		{2, 0, 0, image.Rect(0, 0, 200, 100)},     // pushed back in at the top left
		{4, 1, 1, image.Rect(300, 150, 400, 200)}, // and at the bottom right
	} {
		if got := zoomRect(b, c.zoom, c.cx, c.cy); got != c.want {
			t.Errorf("zoom %d at %.1f,%.1f: %v, want %v", c.zoom, c.cx, c.cy, got, c.want)
		}
	}
}

// + and - zoom the picture in the viewer, the arrows move over it; the left half is red and the right half
// blue, so what is drawn tells which part is shown.
func TestViewerZoomsAndPans(t *testing.T) {
	oldK, oldR := kitty, rawProto
	kitty, rawProto = false, ""
	defer func() { kitty, rawProto = oldK, oldR }()
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 200 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "p.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	a := newActionModel(t)
	pic, err := renderViewerImage(path, 120, 28)
	if err != nil {
		t.Fatal(err)
	}
	a.send(viewMsg{viewer{pic: pic, path: path, title: "t", name: "p.jpg"}})
	const red, blue = "38;2;255;0;0", "38;2;0;0;255"
	shows := func() (r, b bool) {
		s := strings.Join(a.m().viewer.pic.rows, "")
		return strings.Contains(s, red), strings.Contains(s, blue)
	}
	if r, b := shows(); !r || !b {
		t.Fatal("setup: the whole picture has both halves")
	}
	a.run(a.key("+")) // ×2: the middle half, still both colours
	a.run(a.key("+")) // ×4: the middle quarter
	if z := a.m().viewer.zoom; z != 4 || !strings.Contains(ansi.Strip(a.m().View()), "×4") {
		t.Fatalf("zoom %d, and the title should say ×4", z)
	}
	for range 8 {
		a.run(a.send(tea.KeyMsg{Type: tea.KeyLeft}))
	}
	if r, b := shows(); !r || b {
		t.Fatalf("at the left edge only red is in view: red %v blue %v", r, b)
	}
	for range 16 {
		a.run(a.send(tea.KeyMsg{Type: tea.KeyRight}))
	}
	if r, b := shows(); r || !b {
		t.Fatalf("at the right edge only blue is in view: red %v blue %v", r, b)
	}
	a.run(a.key("0"))
	if r, b := shows(); a.m().viewer.zoom != 1 || !r || !b {
		t.Fatal("0 shows the whole picture again")
	}
	a.run(a.key("-")) // already whole: nothing to do, and nothing breaks
	frameOK(t, *a.m())

	// a key while a step is still being drawn is dropped, and a step that comes back after the viewer was
	// closed changes nothing
	first := a.key("+")
	if a.key("+") != nil {
		t.Fatal("a second step started before the first was drawn")
	}
	a.send(tea.KeyMsg{Type: tea.KeyEsc})
	a.run(first)
	if a.m().viewer != nil {
		t.Fatal("a late zoom step reopened the viewer")
	}
}
