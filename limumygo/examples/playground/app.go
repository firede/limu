package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/firede/limu/diagram"
	"github.com/firede/limu/limumygo"
	"github.com/firede/limu/limumygo/mermaid"
	"github.com/firede/limu/scene"
	"github.com/firede/limu/svg"
)

// pad is the room about the diagram in its pane, in DIPs.
const pad = 16

// narrowWidth is the width of a window, in DIPs, under which the editor is above the
// diagram rather than beside it, as on a phone.
const narrowWidth = 640

// The font families the SVG names: the system's, as limumygo draws the diagram in it, on
// a desktop and in a browser alike, and measures it in it.
const (
	fontStack = `system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`
	monoStack = `ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace`
)

// The split is the percentage of the window the text takes: 42 until it is dragged, and
// never so far to a side that a pane is lost.
const (
	defaultSplit = 42
	minSplit     = 15
	maxSplit     = 85
)

// barHeight is the height of the bar over the text and of the bar over the output, in DIPs,
// so that the two line up whatever each holds.
const barHeight = 37

// The views of the output pane.
const (
	viewDiagram = iota
	viewSVG
)

// An outcome is what the newest result showed: the scene of the last text that read, kept
// while the text is in error, with its type and how long it took, and the error. One is
// never changed once it is made, so that a signal of them tells a new one from the last.
type outcome struct {
	scene   *scene.Scene
	typ     diagram.Type
	took    time.Duration
	blank   bool
	problem *problem
}

// app is the playground's state, read and changed on the main thread. MyGo runs the view
// once, so what the view shows is kept in signals, which the elements that read them
// follow. A desktop and a browser show the same app; what differs between them, how a file
// is downloaded, the address a link goes to and whether the appearance is chosen in the
// window, is in desktop.go and web.go.
type app struct {
	// win is the window, nil without one, as with -png and in tests.
	win *mygo.Window
	// post runs a function on the main thread, as win.Update does. When it is nil, text is
	// laid out where it is asked for, as without a window, where no other goroutine can
	// hand a result back.
	post func(func())
	// c is the context of the window the view was made in, for what handlers ask of it.
	c *ui.Context

	buf    *editor.Buffer
	code   *editor.State
	editor ui.Element // the editor of the text, to give it the keyboard focus

	plan      planner
	paneWidth *ui.Signal[float32] // the width of the output pane, in whole DIPs
	wake      func()              // cancels the timer of an edit waiting to be laid out

	split      *ui.Signal[float32] // the percentage of the window the editor takes
	shows      *ui.Signal[int]     // the output pane's view: viewDiagram or viewSVG
	appearance *ui.Signal[string]  // the name of the appearance chosen
	// look is the appearance chosen, System following the window's theme as the system
	// sets it. The view makes it.
	look *ui.Memo[*appearance]

	out     *ui.Signal[*outcome]
	hovered *ui.Signal[string] // the item under the pointer, as the status bar says it

	// The SVG of the scene in an appearance, written when the SVG view shows.
	svgBuf  *editor.Buffer
	svgCode *editor.State
	svgOf   struct {
		sc *scene.Scene
		ap *appearance
	}
	svgDoc string

	// shown, when set, is called once, when the window first shows what the text made: a
	// diagram, an error, or nothing for blank text. The page that loads the playground in
	// a browser waits for it.
	shown func()
	// remember, when set, keeps the text and the appearance for the next run, as the
	// desktop's settings do.
	remember func(src, appearance string)
	// rememberSplit, when set, keeps the split when it changes, as the browser's shell
	// does, for the next visit.
	rememberSplit func(split float32)
}

// newApp is the playground with a text and an appearance.
func newApp(src, appearance string) *app {
	if !knownAppearance(appearance) {
		appearance = appearanceSystem
	}
	a := &app{
		buf:        editor.NewBuffer(src),
		plan:       planner{delay: editDelay},
		paneWidth:  ui.NewSignal[float32](0),
		split:      ui.NewSignal[float32](defaultSplit),
		shows:      ui.NewSignal(viewDiagram),
		appearance: ui.NewSignal(appearance),
		out:        ui.NewSignal(&outcome{}),
		hovered:    ui.NewSignal(""),
	}
	a.buf.SetLanguage(mermaid.Language)
	// Neither editor scrolls past its last line: a text that fits its pane does not scroll.
	a.code = &editor.State{Buffer: a.buf, Label: "Mermaid text", Placeholder: "Type a Mermaid diagram, or choose one of the Examples.", NoScrollPastEnd: true}
	a.svgBuf = editor.NewBuffer("")
	a.svgBuf.SetLanguage(editor.LanguageFor("diagram.svg"))
	a.svgCode = &editor.State{Buffer: a.svgBuf, Label: "SVG", ReadOnly: true, SoftWrap: true, NoScrollPastEnd: true}
	return a
}

// state is what the newest result showed.
func (a *app) state() *outcome { return a.out.Peek() }

// view is the playground: the text and what limu makes of it, side by side, or the text
// above in a narrow window, each under a bar of its own; and the status bar under them.
func (a *app) view() {
	c := ui.Current()
	a.c = c
	// The window is in the theme of the appearance chosen, and System has it follow the
	// system's appearance between the two. The controls take their colors from the theme
	// through style.Palette, so only what has a theme of its own is told of a change: the
	// editors, here, and the diagram, which reads look.
	ui.Effect(func() {
		if ap, ok := appearances[a.appearance.Get()]; ok {
			c.SetTheme(ap.UI)
		} else {
			c.SetThemes(appearances[appearanceLight].UI, appearances[appearanceDark].UI)
		}
	})
	a.look = ui.NewMemo(func() *appearance { return appearanceNamed(a.appearance.Get(), c.Theme().Dark) })
	ui.Effect(func() {
		ap := a.look.Get()
		a.code.Theme, a.svgCode.Theme = ap.Code, ap.Code
		a.code.Refresh()
		a.svgCode.Refresh()
	})
	// The text is laid out when it changes, a moment after the last edit, and when the
	// width its diagram has changes.
	ui.Watch(func() [2]float64 {
		return [2]float64{float64(a.code.Version()), float64(a.paneWidth.Get())}
	}, func(_, _ [2]float64) { a.layout() })
	if a.rememberSplit != nil {
		// The first value is the split the app was given, which is kept already.
		ui.Watch(a.split.Get, func(split, last float32) {
			if last != 0 {
				a.rememberSplit(split)
			}
		})
	}
	ui.Watch(func() bool {
		o := a.out.Get()
		return o.scene != nil || o.blank || o.problem != nil
	}, func(made, _ bool) {
		if made && a.shown != nil {
			shown := a.shown
			a.shown = nil
			shown()
		}
	})
	size := c.Size()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		text := func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				a.toolbar()
				editor.View(a.code).Style(s.Grow(1), s.Width(s.Fill)).Ref(&a.editor)
			})
		}
		// The panes are made anew when the window turns narrow or wide, and keep what they
		// show, which is the app's.
		ui.DynamicOn(func() bool {
			w := size.Get().Width
			return w > 0 && w < narrowWidth
		}, func(narrow bool) {
			split := ui.SplitPercent
			if narrow {
				split = ui.SplitVerticalPercent
			}
			split(a.split, text, a.output).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
		})
		a.statusBar()
	})
}

// toolbar is the bar over the text, as high as the bar over the output: the Examples menu,
// which replaces the text, and on a desktop the appearances.
func (a *app) toolbar() {
	ui.Toolbar(func() {
		ui.MenuButton("Examples", func(m *ui.Menu) { examplesMenu(m, a.load) })
		if appearanceMenu {
			ui.Spacer()
			ui.MenuButton("Appearance", func(m *ui.Menu) {
				for i, name := range appearanceNames {
					if i == 1 {
						m.Separator()
					}
					m.Item(name).Checked(name == a.appearance.Peek()).OnClick(func() {
						a.setAppearance(name)
					})
				}
			})
		}
	}).Label("Text").Style(s.Width(s.Fill), s.Height(barHeight), s.Padding(4, 8), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0))
}

// The kinds of what the output pane shows under its bar.
const (
	paneWaiting = iota // nothing laid out yet
	paneBlank          // a blank text
	paneProblem        // a text in error, with no diagram of an older text to show
	paneDiagram
	paneSVG
)

// output is the pane of what limu makes of the text: the diagram, or its SVG, under a bar
// of the views and of what can be done with the diagram, Copy link and Download, which are
// icons, so that the bar fits a narrow pane. The SVG has no button to copy it: its view is
// an editor that is only read, whose text is selected and copied as any text is.
func (a *app) output() {
	pane := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	// The width the diagram has is the pane's, less the room about it. When it changes,
	// the diagram is laid out again to fit it.
	size := pane.Size()
	ui.Watch(func() float32 { return float32(math.Floor(float64(size.Get().Width))) }, func(w, _ float32) { a.paneWidth.Set(w) })
	pane.Children(func() {
		ui.Toolbar(func() {
			segmented(a.shows, "Diagram", "SVG").Label("View")
			ui.Spacer()
			iconButton(linkIcon, "Copy link").Tooltip("Copy a link that opens this diagram in the playground").OnClick(func() {
				a.share()
			})
			iconButton(downloadIcon, "Download").Tooltip("Download the diagram").Menu(func(m *ui.Menu) {
				none := a.state().scene == nil
				m.Item("SVG").Disabled(none).OnClick(func() {
					a.downloadSVG(a.look.Peek())
				})
				m.Item("PNG").Disabled(none).OnClick(func() {
					a.downloadPNG(a.look.Peek())
				})
			})
		}).Label("Output").Style(s.Width(s.Fill), s.Height(barHeight), s.Padding(4, 8), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0))
		// What is under the bar is made anew when its kind changes, and not when another
		// scene of the same kind comes, which the diagram and the SVG follow.
		ui.DynamicOn(func() int {
			switch o := a.out.Get(); {
			case o.scene != nil && a.shows.Get() == viewDiagram:
				return paneDiagram
			case o.scene != nil:
				return paneSVG
			case o.blank:
				return paneBlank
			case o.problem != nil:
				return paneProblem
			}
			return paneWaiting
		}, func(kind int) {
			switch kind {
			case paneDiagram:
				a.diagram()
			case paneSVG:
				ui.Effect(func() { a.ensureSVG(a.out.Get().scene, a.look.Get()) })
				editor.View(a.svgCode).Style(s.Grow(1), s.Width(s.Fill))
			default:
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(6)).Children(func() {
					// A title is a little larger than the window's text, whatever its theme.
					title := s.Of(s.FontSize(func() float32 { return a.c.Theme().Rem(1.15) }), s.FontWeight(s.Bold))
					muted := s.TextColor(s.Palette.TextMuted)
					switch kind {
					case paneBlank:
						ui.Text("Nothing to draw yet").Style(title)
						ui.Text("Type a diagram's text, or choose one of the Examples.").Style(muted)
					case paneProblem:
						ui.Text("No diagram").Style(title)
						ui.Text("The diagram shows here once its text reads.").Style(muted)
					default:
						ui.Text("Laying out…").Style(muted)
					}
				})
			}
		})
	})
}

// diagram shows the scene in a scroll view, centered in the pane while it is narrower, and
// dimmed while the text is in error, as it is then the drawing of an older text. It follows
// the scene and the appearance: another scene, or another look, is drawn in the same
// element.
func (a *app) diagram() {
	ui.ScrollView().Style(s.Overflow(s.ScrollBoth), s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(pad), s.MinWidth(a.paneWidth), s.Justify(s.Center), s.Align(s.Start)).Children(func() {
			w := limumygo.ViewFunc(
				func() *scene.Scene { return a.out.Get().scene },
				func() *limumygo.Options { return a.look.Get().Options },
			)
			w.Element().Label(func() string { return typeTitle(a.out.Get().typ) + " diagram" }).Style(s.Opacity(func() float32 {
				if a.out.Get().problem != nil {
					return 0.35
				}
				return 1
			}))
			w.OnHover(func(it *scene.Item) {
				if it == nil {
					a.hovered.Set("")
					return
				}
				a.hovered.Set(describe(it))
			})
			// The diagram goes with its pane, and the pointer is then over none of its items.
			ui.OnCleanup(func() { a.hovered.Set("") })
		})
	})
}

func (a *app) statusBar() {
	small := s.FontSize(12)
	muted := s.Of(small, s.TextColor(s.Palette.TextMuted))
	danger := s.Of(small, s.TextColor(s.Palette.Danger), s.MaxLines(1))
	ui.Row().Style(s.Width(s.Fill), s.Padding(5, 12), s.Gap(16), s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0)).Role(ui.RoleStatus).Children(func() {
		// What the bar says of the result is made anew with each result.
		ui.Dynamic(func() {
			o := a.out.Get()
			switch p := o.problem; {
			case p != nil && p.Located:
				b := ui.Box().Role(ui.RoleButton).Label(p.Status).Focusable().Style(s.Cursor(s.CursorPointer), s.Shrink(1)).Tooltip(p.Detail)
				b.Children(func() {
					ui.Text(p.Status).Style(danger)
				})
				b.OnClick(func() {
					a.code.GoTo(a.buf.Pos(p.Start))
					a.code.Select(p.Start, p.End)
					a.editor.Focus()
				})
			case p != nil:
				ui.Text(p.Status).Style(danger, s.Shrink(1)).Tooltip(p.Detail)
			case o.blank:
				ui.Text("No diagram").Style(muted)
			case o.scene != nil:
				ui.Text(typeTitle(o.typ) + " · laid out in " + milliseconds(o.took)).Style(muted)
			default:
				ui.Text("Laying out…").Style(muted)
			}
		})
		ui.Box().Style(s.Grow(1))
		ui.Text(a.hovered).Style(muted, s.MaxLines(1))
	})
}

// milliseconds says how long something took, to a tenth of a millisecond under ten.
func milliseconds(d time.Duration) string {
	ms := float64(d) / float64(time.Millisecond)
	if ms < 10 {
		return fmt.Sprintf("%.1f ms", ms)
	}
	return fmt.Sprintf("%.0f ms", ms)
}

// describe says what an item is, for the status bar: its role and its id.
func describe(it *scene.Item) string {
	if it.ID == "" {
		return string(it.Role)
	}
	return string(it.Role) + " " + it.ID
}

// layout starts laying the text out when the planner says it is time: on another
// goroutine, its result handed back to the main thread through post, or at once when post
// is nil. Only the newest job's result is shown. An edit that waits for its moment is
// looked at again when the moment comes.
func (a *app) layout() {
	if a.wake != nil {
		a.wake()
		a.wake = nil
	}
	width := float64(a.paneWidth.Peek()) - 2*pad
	start, wait := a.plan.next(a.buf.Version(), width, a.c.Now())
	if wait > 0 {
		a.wake = a.c.After(wait, a.layout)
	}
	if !start {
		return
	}
	j := job{stamp: a.plan.stamp, version: a.buf.Version(), src: a.buf.String(), width: width}
	if a.post == nil {
		a.apply(j.run())
		return
	}
	go func() {
		r := j.run()
		a.post(func() { a.apply(r) })
	}()
}

// apply shows a result, unless a newer job started since its own did.
func (a *app) apply(r result) {
	if !a.plan.current(r.stamp) {
		return
	}
	last := a.state()
	o := &outcome{blank: r.blank}
	var diags []editor.Diagnostic
	switch {
	case r.blank:
	case r.err != nil:
		// The diagram of the last text that read stays, under its error.
		o.scene, o.typ, o.took = last.scene, last.typ, last.took
		p := problemOf(r.src, r.err)
		o.problem = &p
		if p.Located {
			diags = []editor.Diagnostic{{Start: p.Start, End: p.End, Severity: editor.SeverityError, Message: p.Detail, Source: "limu"}}
		}
	default:
		o.scene, o.typ, o.took = r.scene, r.typ, r.took
	}
	a.out.Set(o)
	a.code.SetDiagnostics(r.version, diags)
	a.save(r.src)
}

// ensureSVG writes the SVG of a scene in an appearance, if it has not yet, and shows it in
// the SVG view, indented.
func (a *app) ensureSVG(sc *scene.Scene, ap *appearance) {
	if sc == nil || a.svgOf.sc == sc && a.svgOf.ap == ap {
		return
	}
	a.svgOf.sc, a.svgOf.ap = sc, ap
	a.svgDoc = svg.Render(sc, svgOptions(ap))
	a.svgBuf.Reset(formatSVG(a.svgDoc))
}

// svgOptions write a scene as SVG in an appearance, as the diagram is drawn in the window.
func svgOptions(ap *appearance) *svg.Options {
	return &svg.Options{Look: ap.Diagram, FontFamily: fontStack, MonoFamily: monoStack}
}

// load shows a new text, laid out at once: an example's, or a link's.
func (a *app) load(src string) {
	a.buf.Reset(src)
	a.plan.urgent = true
	a.code.GoTo(editor.Pos{})
}

// setAppearance changes the appearance. It only draws the diagram again: the scene stays
// as it was laid out, as nothing of the look moves anything.
func (a *app) setAppearance(name string) {
	a.appearance.Set(name)
	a.save(a.buf.String())
}

func (a *app) save(src string) {
	if a.remember != nil {
		a.remember(src, a.appearance.Peek())
	}
}

// toast says a message in the window, when there is one.
func (a *app) toast(message string) {
	if a.c != nil {
		a.c.Toast(message)
	}
}

// share copies a link that opens the text in the playground on the website, or in the
// browser's playground, where it runs, or says that the text is too long for one.
func (a *app) share() {
	link, ok := shareLink(pageURL(), a.buf.String())
	if !ok {
		a.toast("This diagram's text is too long for a link")
		return
	}
	a.c.WriteClipboard(link)
	a.toast("Copied a link to this diagram")
}

// fileName is the name a download of the diagram offers, after its type.
func (a *app) fileName(ext string) string {
	typ := a.state().typ
	if typ == "" {
		return "diagram" + ext
	}
	return string(typ) + ext
}

func (a *app) downloadSVG(ap *appearance) {
	a.download(a.fileName(".svg"), "image/svg+xml", []byte(svg.Render(a.state().scene, svgOptions(ap))))
}

// downloadPNG draws the diagram as limumygo draws it in the window, at twice its size, on
// its background.
func (a *app) downloadPNG(ap *appearance) {
	var b bytes.Buffer
	if err := png.Encode(&b, scenePNG(a.state().scene, ap, 2)); err != nil {
		a.toast("Could not draw the PNG: " + err.Error())
		return
	}
	a.download(a.fileName(".png"), "image/png", b.Bytes())
}

// scenePNG draws a scene in an appearance, on its background, at scale device pixels to a
// DIP, as ui.Render draws a view sized to the scene.
func scenePNG(sc *scene.Scene, ap *appearance, scale float32) *image.RGBA {
	w, h := int(math.Ceil(sc.Width)), int(math.Ceil(sc.Height))
	return ui.Render(func() {
		ui.Current().SetTheme(ap.UI)
		ui.Box().Style(s.Width(float32(w)), s.Height(float32(h)), s.Background(s.Palette.Background)).Children(func() {
			limumygo.View(sc, ap.Options)
		})
	}, w, h, scale)
}
