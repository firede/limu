package limumygo

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/firede/limu/scene"
)

// Slop is how far from a line, in DIPs, the pointer is still over it.
const Slop = 4

// A Widget is a scene shown in an element, as View builds it.
type Widget struct {
	el      ui.Element
	scene   *ui.Memo[*scene.Scene]
	options *ui.Memo[*Options]
	hovered *ui.Signal[*scene.Item]
	onHover func(*scene.Item)
	onClick func(*scene.Item)

	x, y    float32     // where the pointer last was in the element, in DIPs
	over    bool        // whether the pointer is over the element
	press   scene.Point // where the primary button last went down, in the scene's units
	pressed bool
}

// View builds an element the size of a scene, at the options' Scale, that draws it from its
// top left corner. The item under the pointer shows its Tooltip, and the pointer is a hand
// over one with a Link; Hovered and OnHover tell which item that is, OnClick which one is
// clicked, and following a link is the host's to do. Assistive technology reads the diagram
// as an image, named by the scene's Title and described by its Desc.
//
// MyGo runs a view once, so the element shows this scene in these options for as long as it
// lasts. ViewFunc builds one whose scene or options change.
func View(sc *scene.Scene, o *Options) *Widget {
	return ViewFunc(func() *scene.Scene { return sc }, func() *Options { return o })
}

// ViewFunc builds an element as View does, of the scene and the options two functions give,
// which it follows: when a signal either of them read changes, the element takes the size of
// the new scene and draws it. A scene that is nil is an element of no size. options may be
// nil, for the defaults.
func ViewFunc(sc func() *scene.Scene, options func() *Options) *Widget {
	if options == nil {
		options = func() *Options { return nil }
	}
	w := &Widget{
		scene:   ui.NewMemo(sc),
		options: ui.NewMemo(options),
		hovered: ui.NewSignal[*scene.Item](nil),
	}
	// size is a side of the scene in DIPs, as side gives it in the scene's units.
	size := func(side func(*scene.Scene) float64) func() float32 {
		return func() float32 {
			sc := w.scene.Get()
			if sc == nil {
				return 0
			}
			return float32(side(sc) * w.options.Get().scale())
		}
	}
	el := ui.Box().Role(ui.RoleImage).Style(
		mygostyle.Width(size(func(sc *scene.Scene) float64 { return sc.Width })),
		mygostyle.Height(size(func(sc *scene.Scene) float64 { return sc.Height })),
		mygostyle.Cursor(func() mygostyle.CursorShape {
			if it := w.hovered.Get(); it != nil && it.Link != "" {
				return mygostyle.CursorPointer
			}
			return 0
		}),
	)
	w.el = el
	el.Label(func() string {
		if sc := w.scene.Get(); sc != nil {
			return sc.Title
		}
		return ""
	})
	el.Description(func() string {
		if sc := w.scene.Get(); sc != nil {
			return sc.Desc
		}
		return ""
	})
	// MyGo starts a tip as the pointer comes over an element that has one, and not as an
	// element the pointer is on already gets one. So the tip of an item is that of an
	// element of its own, which covers the diagram while the pointer is over the item and is
	// made anew for another item. It takes no press: one goes to the diagram under it.
	el.Children(func() {
		ui.DynamicOn(func() *scene.Item {
			if it := w.hovered.Get(); it != nil && it.Tooltip != "" {
				return it
			}
			return nil
		}, func(it *scene.Item) {
			if it != nil {
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Left(0)).Tooltip(it.Tooltip)
			}
		})
	})
	el.OnPointerMove(func(x, y float32) {
		w.x, w.y, w.over = x, y, true
		w.hover()
	})
	el.OnHover(func(in bool) {
		w.over = in
		w.hover()
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		// A press captures the pointer, whose moves come here until its release.
		w.x, w.y = ev.X, ev.Y
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			w.press, w.pressed = w.at(ev.X, ev.Y), true
		}
		w.hover()
	})
	el.OnClick(func() {
		if !w.pressed {
			return
		}
		w.pressed = false
		if w.onClick != nil {
			w.onClick(w.itemAt(w.press))
		}
	})
	// Draw runs as the element paints and follows no signal, so the scene and the options
	// are read without following them, and an effect paints the element again when either
	// changes. The item under the pointer is found again in the new scene.
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if sc := w.scene.Peek(); sc != nil {
			Paint(p, sc, r.X, r.Y, w.options.Peek())
		}
	})
	ui.Effect(func() {
		w.scene.Get()
		w.options.Get()
		el.Repaint()
		w.hover()
	})
	return w
}

// at is a point of the element, in DIPs, in the scene's units.
func (w *Widget) at(x, y float32) scene.Point {
	k := w.options.Peek().scale()
	return scene.Point{X: float64(x) / k, Y: float64(y) / k}
}

// itemAt is the item of the scene at a point, in the scene's units, as ItemAt finds it.
func (w *Widget) itemAt(pt scene.Point) *scene.Item {
	sc := w.scene.Peek()
	if sc == nil {
		return nil
	}
	return ItemAt(sc, pt, Slop/w.options.Peek().scale())
}

// hover finds the item under the pointer again, and tells OnHover's function when it is
// another one.
func (w *Widget) hover() {
	var it *scene.Item
	if w.over {
		it = w.itemAt(w.at(w.x, w.y))
	}
	if it == w.hovered.Peek() {
		return
	}
	w.hovered.Set(it)
	if w.onHover != nil {
		w.onHover(it)
	}
}

// Label names the diagram for assistive technology, in place of the scene's Title.
func (w *Widget) Label(s string) *Widget {
	w.el.Label(s)
	return w
}

// Element returns the widget's element, to place it or give it a background.
func (w *Widget) Element() ui.Element { return w.el }

// Hovered returns the item under the pointer, as ItemAt finds it, or nil. It is read as a
// signal is: what reads it in a binding, a memo or an effect is run again when the pointer
// comes over another item.
func (w *Widget) Hovered() *scene.Item { return w.hovered.Get() }

// OnHover runs fn when the pointer comes over another item, with the item, or with nil when
// it leaves the items.
func (w *Widget) OnHover(fn func(*scene.Item)) *Widget {
	w.onHover = fn
	return w
}

// OnClick runs fn when the primary button clicks the diagram, with the item it went down on,
// or with nil when it went down on none.
func (w *Widget) OnClick(fn func(*scene.Item)) *Widget {
	w.onClick = fn
	return w
}
