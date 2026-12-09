// Command scene shows two scenes laid out by hand in a window, drawn by the limumygo
// package, and tells which item the pointer is over and which was clicked; with -png, it
// renders them to a PNG without one:
//
//	go run ./examples/scene
//	go run ./examples/scene -png scene.png -scale 2
package main

import (
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/firede/limu/limumygo"
	"github.com/firede/limu/limumygo/internal/samples"
	"github.com/firede/limu/scene"
)

// The size of the window, in DIPs.
const width, height = 760, 400

// app is the example's state. What the view shows of it is kept in signals, as MyGo runs
// the view once and follows the signals it reads.
type app struct {
	scenes  []*scene.Scene
	opts    *limumygo.Options
	hovered *ui.Signal[string]
	clicked *ui.Signal[string]
}

func newApp(scenes []*scene.Scene, opts *limumygo.Options) *app {
	return &app{scenes: scenes, opts: opts, hovered: ui.NewSignal(""), clicked: ui.NewSignal("")}
}

func (a *app) view() {
	ui.Column().Style(style.Width(width), style.Height(height), style.Padding(16), style.Gap(12), style.Background(style.Palette.Background)).Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
			for _, sc := range a.scenes {
				w := limumygo.View(sc, a.opts)
				w.Element().Style(style.Background(style.RGB(255, 255, 255)), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
				w.OnHover(func(it *scene.Item) {
					if it == nil {
						a.hovered.Set("")
						return
					}
					a.hovered.Set(describe(it))
				})
				w.OnClick(func(it *scene.Item) {
					if it == nil {
						return
					}
					clicked := describe(it)
					if it.Link != "" {
						clicked += " → " + it.Link
					}
					a.clicked.Set(clicked)
				})
			}
		})
		ui.Text(func() string { return "Over: " + or(a.hovered.Get(), "nothing") }).Style(style.TextColor(style.Palette.TextMuted))
		ui.Text(func() string { return "Clicked: " + or(a.clicked.Get(), "nothing yet") }).Style(style.TextColor(style.Palette.TextMuted))
	})
}

func describe(it *scene.Item) string {
	s := string(it.Role)
	if it.ID != "" {
		s += " " + it.ID
	}
	if it.Label != nil && len(it.Label.Lines) > 0 {
		var text string
		for _, sp := range it.Label.Lines[0] {
			text += sp.Text
		}
		s += fmt.Sprintf(" %q", text)
	}
	return s
}

func or(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func main() {
	out := flag.String("png", "", "render the scenes to this PNG file and exit")
	scale := flag.Float64("scale", 1, "the scale of the PNG")
	flag.Parse()
	// The scenes are measured with the fonts they are drawn in.
	fonts := limumygo.DefaultFonts
	a := newApp([]*scene.Scene{samples.Flowchart(fonts), samples.Features(fonts)}, &limumygo.Options{Fonts: fonts})
	if *out != "" {
		img := ui.Render(a.view, width, height, float32(*scale))
		f, err := os.Create(*out)
		if err != nil {
			log.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			log.Fatal(err)
		}
		if err := f.Close(); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "limu scenes",
			Width:   width,
			Height:  height,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
