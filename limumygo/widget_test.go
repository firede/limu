package limumygo

import (
	"image/color"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/firede/limu/limumygo/internal/samples"
	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
)

func id(it *scene.Item) string {
	if it == nil {
		return "<nil>"
	}
	return it.ID + "/" + string(it.Role)
}

func TestItemAt(t *testing.T) {
	sc := samples.Flowchart(goFonts)
	for _, c := range []struct {
		x, y float64
		want string
	}{
		{100, 60, "A/flowchart.node"},
		{100, 155, "B/flowchart.node"},
		{100, 100, "/flowchart.edge-label"},   // the label of the edge, a text with no box
		{101.5, 85, "L_A_B_0/flowchart.edge"}, // near the line
		{100, 117, "L_A_B_0/flowchart.edge"},  // on the arrow
		{110, 85, "g1/flowchart.cluster"},     // too far from the line
		{200, 200, "g1/flowchart.cluster"},
		{120, 24, "g1/flowchart.cluster"}, // its label
		{2, 2, "<nil>"},
	} {
		if got := id(ItemAt(sc, scene.Point{X: c.x, Y: c.y}, Slop)); got != c.want {
			t.Errorf("at %v,%v: %s, want %s", c.x, c.y, got, c.want)
		}
	}

	// A turned label is found where it is drawn.
	f := samples.Features(goFonts)
	if got := id(ItemAt(f, scene.Point{X: 60, Y: 140}, 0)); got != "up/test.text" {
		t.Errorf("turned label: %s", got)
	}
	if got := id(ItemAt(f, scene.Point{X: 90, Y: 170}, 0)); got != "frame/test.frame" {
		t.Errorf("beside the turned label: %s", got)
	}
	// Lines only are found near them, as edges are.
	if got := id(ItemAt(f, scene.Point{X: 41, Y: 100}, 2)); got != "life/sequence.lifeline" {
		t.Errorf("lifeline: %s", got)
	}
}

func TestView(t *testing.T) {
	sc := samples.Flowchart(goFonts)
	var hovered, clicked *scene.Item
	tt := ui.NewTester(func() {
		View(sc, &Options{Fonts: goFonts, Scale: 2}).
			OnHover(func(it *scene.Item) { hovered = it }).
			OnClick(func(it *scene.Item) { clicked = it })
	}, 480, 440)
	if _, ok := tt.Find("A <sample>"); !ok {
		t.Error("the diagram is not named by its title")
	}
	tt.MoveTo(ui.Point{X: 200, Y: 120}) // over A, at twice the size
	if id(hovered) != "A/flowchart.node" {
		t.Errorf("hovered %s", id(hovered))
	}
	if tt.Cursor() != s.CursorPointer {
		t.Error("no hand over a link")
	}
	// A tip shows once the pointer rests on what has it, which it had not as it came.
	tt.MoveTo(ui.Point{X: 201, Y: 121})
	tt.Advance(2 * time.Second)
	if !tt.HasText("Where it starts") {
		t.Errorf("no tooltip: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 203, Y: 170}) // near the edge
	if id(hovered) != "L_A_B_0/flowchart.edge" {
		t.Errorf("hovered %s", id(hovered))
	}
	if tt.Cursor() == s.CursorPointer {
		t.Error("a hand over no link")
	}
	tt.ClickAt(ui.Point{X: 200, Y: 310})
	if id(clicked) != "B/flowchart.node" {
		t.Errorf("clicked %s", id(clicked))
	}
	// A click on no item says so, and the pointer over none is over nil.
	tt.ClickAt(ui.Point{X: 2, Y: 2})
	if clicked != nil || hovered != nil {
		t.Errorf("at no item: clicked %s, hovered %s", id(clicked), id(hovered))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read and not followed: %v", u)
	}
}

// ViewFunc follows the scene and the options its functions give: the element takes the size
// of another scene and of another scale, draws it, and finds the item under the pointer in
// it.
func TestViewFunc(t *testing.T) {
	flow, features := samples.Flowchart(goFonts), samples.Features(goFonts)
	one, two := &Options{Fonts: goFonts}, &Options{Fonts: goFonts, Scale: 2}
	sc, o := ui.NewSignal(flow), ui.NewSignal(one)
	var w *Widget
	var hovered *scene.Item
	tt := ui.NewTester(func() {
		w = ViewFunc(sc.Get, o.Get).OnHover(func(it *scene.Item) { hovered = it })
	}, 1000, 1000)
	size := func() (float32, float32) {
		b := w.Element().Bounds()
		return b.W, b.H
	}
	if gw, gh := size(); gw != float32(flow.Width) || gh != float32(flow.Height) {
		t.Errorf("size %v by %v, of a scene %v by %v", gw, gh, flow.Width, flow.Height)
	}
	tt.MoveTo(ui.Point{X: 100, Y: 60})
	if id(hovered) != "A/flowchart.node" {
		t.Errorf("hovered %s", id(hovered))
	}
	before := tt.Image()
	sc.Set(features)
	tt.Frame()
	if gw, gh := size(); gw != float32(features.Width) || gh != float32(features.Height) {
		t.Errorf("size %v by %v, of a scene %v by %v", gw, gh, features.Width, features.Height)
	}
	if _, ok := tt.Find("A <sample>"); ok {
		t.Error("the diagram is still named by the first scene's title")
	}
	if want := id(ItemAt(features, scene.Point{X: 100, Y: 60}, Slop)); id(hovered) != want {
		t.Errorf("hovered %s in the new scene, want %s", id(hovered), want)
	}
	if diffImages(before, tt.Image()) == "" {
		t.Error("the new scene was not drawn")
	}
	o.Set(two)
	tt.Frame()
	if gw, gh := size(); gw != 2*float32(features.Width) || gh != 2*float32(features.Height) {
		t.Errorf("size %v by %v at twice the scale", gw, gh)
	}
	// No scene is an element of no size.
	sc.Set(nil)
	tt.Frame()
	if gw, gh := size(); gw != 0 || gh != 0 || hovered != nil {
		t.Errorf("no scene: size %v by %v, hovered %s", gw, gh, id(hovered))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read and not followed: %v", u)
	}
}

// Paths too large for one of MyGo's masks are drawn, and under a transform, which zooms
// in here on a scene drawn at half the scale, as well.
func TestLargePaths(t *testing.T) {
	sc := &scene.Scene{Width: 100, Height: 100, Items: []scene.Item{
		{
			Kind:  scene.Mark,
			Parts: []scene.Part{{Path: new(scene.Path).Polygon(-2000, -2000, 3000, -2000, 3000, 3000, -2000, 3000)}},
			Style: style.Style{Fill: style.Of(style.Hex("#00f")), Stroke: style.None},
		},
		{
			Kind:  scene.Edge,
			Parts: []scene.Part{{Path: new(scene.Path).MoveTo(-3000, 50).CubeTo(-1000, 50, 1000, 50, 3000, 50), Paint: scene.StrokeOnly}},
			Style: style.Style{Stroke: style.Of(style.Hex("#f00")), StrokeWidth: style.N(4)},
		},
		{
			Kind:  scene.Edge,
			Parts: []scene.Part{{Path: new(scene.Path).MoveTo(24, -3000).LineTo(24, 3000), Paint: scene.StrokeOnly}},
			Style: style.Style{Stroke: style.Of(style.Hex("#0f0")), StrokeWidth: style.N(4), Dash: style.Dashes(1000, 1)},
		},
	}}
	for _, zoom := range []bool{false, true} {
		img := ui.Render(func() {
			ui.Box().Style(s.Width(100), s.Height(100)).Draw(func(p *ui.Painter, r ui.Rect) {
				if !zoom {
					Paint(p, sc, r.X, r.Y, nil)
					return
				}
				p.Transform(ui.Scaling(2, 2).Around(r.X, r.Y), func() { Paint(p, sc, r.X, r.Y, &Options{Scale: 0.5}) })
			})
		}, 100, 100, 1)
		for _, c := range []struct {
			x, y int
			want color.RGBA
		}{
			{80, 80, color.RGBA{0, 0, 255, 255}},
			{80, 50, color.RGBA{255, 0, 0, 255}},
			{24, 80, color.RGBA{0, 255, 0, 255}},
		} {
			if got := img.RGBAAt(c.x, c.y); got != c.want {
				t.Errorf("zoom %v, at %d,%d: %v, want %v", zoom, c.x, c.y, got, c.want)
			}
		}
	}
}
