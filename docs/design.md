# Design

This document is for people who work on limu. The website's
[Architecture](https://limu.firede.com/architecture) page is the short version for people
who use it.

## Stages

```
text ──parse──▶ model ──layout──▶ scene.Scene ──backend──▶ SVG, a GPU, a grid of pixels
                         ▲                         ▲
                 layout.Options             style.Look
         (measurer, font size, width,  (theme, overrides, and the
          padding, snap, routing:       backend's own drawing: how they look)
          where things are)
```

Anything that changes where things are belongs to layout, and changing it lays the diagram
out again. That covers the measurer and its fonts, the text size, the width the host has
and whether a diagram may turn to fit it, the padding around a diagram, a grid to snap to,
how edges are routed, which parts of diagrams are set in the monospace face
(`Options.Monospace`, Pele's `monospace`), and the present and time zone of a gantt chart. `Padding` is nil for
Pele's 8 and may be set to 0, and `Options.Pad` reads it. Everything else is style, which
is settled only when a scene is drawn, so changing it only redraws.

`limu.Parse` takes what Pele's `parse` takes, the limits for the text and configuration
beneath the diagram's own. It returns a `limu.Diagram`, whose `Layout` method takes a
`layout.Options`. Laying out a diagram changes neither its model nor its configuration (a
gantt chart is scheduled in a copy), so one `Diagram` can be laid out many times, from
many goroutines at once. `limu.Layout` does both steps in one call, and `limu.Types` and
`limu.Supports` say which diagrams limu reads.

The scenes that `limu.Layout` and `Diagram.Layout` return hold only finite numbers and are
snapped to `Options.Snap`. Where Pele would draw NaN, as for `sankey\na,b,5e-324`, they
return a `diagram.Error` with code `diagram.Limit` instead. A diagram package's own
`Layout` neither snaps its scene nor checks it.

| Package | What it does |
|---|---|
| `limu` | Parses a diagram and lays it out. |
| `diagram` | Reads the front matter, directives and type every diagram shares, as Pele's `preprocess.ts`, `detect.ts` and `core.ts` do. Each type has a package under it that parses and lays out that type, and what they share is under `diagram/internal`. |
| `text` | Measures text with a `Measurer` and lays out labels with line breaks, wrapping, emphasis, icons and entities. `text.Arial` measures from a table of Arial's advances, as Pele's `metricsMeasurer` does. |
| `scene` | Describes a laid-out diagram. |
| `style` | Holds themes and overrides for each role. |
| `layout` | Holds the options that change where things go. |
| `svg` | Renders a scene as SVG, with theme colors as CSS variables. |
| `limumygo` | Draws a scene with MyGo and finds the item under the pointer. It's a module of its own, so the rest of limu needs only the standard library. `limumygo/mermaid` adds Mermaid to MyGo's code editor. |

## The scene

A `scene.Scene` is a list of `scene.Item`s in the order they are drawn. An item says what
it is with its `Kind`, its `Role` (`"flowchart.node"`) and, if it has an outline, its
`Shape` (`"diam"`). It says where it is with its `Box` and, for an edge, its `Route`, the
corners of the line the edge takes.

What `Box` holds depends on the kind. For a node or a group, it's the box of the shape. For
an edge, it's the box the path lies in, including the control points of its curves. For a
mark, it's the box of what it draws. For a `Text` item, it's the box the diagram sets the
label in, such as an edge label's patch, or nothing where the diagram gives the label none.
`Item.LabelBox` is where the label is drawn, laid out around its point as `Align` and
`Rotate` say.

Every edge has a route. A self-loop, which no layout routes, gets the corners its curve is
drawn around (`Path.Corners`), so that a backend with a look of its own has a line to draw.

An item's `Class` holds the classes the diagram's author gave it. Its `Tags` hold what the
diagram says about it beyond its role, which Pele writes among the classes of what it
draws. Examples are a C4 element's kind and `external`, a gantt task's state, the branch a
gantt section or mindmap node is in (`section-0`…), a wardley component's sourcing, `reset`
on an event modeling frame, and `clickable` on anything with a click. The svg backend writes
the tags and then the classes as an element's classes.

An item also carries what a plain backend needs to draw it.

- `Parts` is its outline, as paths and boxes, each with how it's painted in the item's
  style. A part is a path when its `Path` is set and otherwise the box `Box`. `Rounded`
  applies only to a box. A box whose corners take the theme's radius is a box with
  `Rounded` set, not a path, so the radius stays a matter of style.
- `Ends` are the markers at the ends of an edge, with where their tips are and which way
  they point. `Marker.Outline` gives the parts Pele draws them with.
- `Label` is text laid out in lines and spans, already measured, with the point it's drawn
  around, its alignment and its rotation.
- `Style` holds the diagram's own colors for the item, as theme tokens, and `Author` holds
  what the diagram's author set with `classDef` and `style` lines and with a palette.

A part's `Painting` says which of the style's colors it takes, so a part keeps its role
when a theme changes them.

A palette is the series colors a diagram's own theme variables set, as Pele 1.13 reads
Mermaid's palette variables. They are `pie1`…`pie8` for pie charts, `git0`…`git7` for git
graphs, `cScale0`…`cScale7` for timelines, radar charts and treemaps, `cScale1`…`cScale8`
for mindmaps, `venn1`…`venn8` for venn diagrams, which repeat the ones set, and
`xyChart.plotColorPalette` for XY charts, a list that repeats. Each entry is a color,
`None` for `transparent`, `Fg` for `currentColor`, or unset where the variable leaves the
theme's color. In six of those diagrams a palette is the only way the text sets a color, and
in treemaps and venn diagrams it sits beside their style lines, so it is the author's color
like any other. A diagram writes it into the `Author` style of each item it draws in a series
the palette sets, in the fill, the stroke or the text the item takes the series in, at the
opacity it draws the series at. The item's own `Style` keeps the series, so its role in the
theme doesn't change. Where the author's own style lines set the same field, they win, as
Pele's inline style wins over its series variable. `css.ReadPalette` reads a palette, and
`Palette.Paint` gives its colors to the items.

| Painting | Fill | Stroke | For |
|---|---|---|---|
| `FillAndStroke` | the style's fill | the style's stroke | most outlines |
| `StrokeOnly` | none | the style's stroke | an edge, the lid of a cylinder |
| `FillOnly` | the style's fill | none | the body of a datastore |
| `Solid` | the theme's line | the style's stroke | the dot of a final state, the bar of a fork |
| `Hollow` | the theme's background, or the style's ground | the style's stroke | the ring of a final state, which hides what is under it, and an open marker |
| `Shade` | the theme's background, or on a fill the author set that ink picks a color on, the one of foreground and background that stands out less (`Look.Shade`). It's laid at 60% opacity over the parts below when the author set a fill | none | a stripe of an entity's table |
| `Dot` | the color of the item's stroke | none | the dot of a central connection on a sequence diagram's message |

Paths have four kinds of step (move, line, quadratic curve and cubic curve) and can close.
MyGo's paths have no arcs, so an arc becomes cubic curves as it's added, one for each
quarter turn or less. An arc whose radii or ends describe no ellipse becomes a line to its
end.

`Scene.Snap` moves everything onto a grid, which means each side of a box and each point a
path passes through. In the path of an edge, a node, a group or a text item, each control
point of a curve moves with the point it leans on, so a rounded corner still turns from one
line into the next, and the lines meet the boxes and markers they lead to. A path of curves
alone, such as a circle, and the path of a mark, such as an icon, move as a whole, by
whatever puts the first point on the grid, so they keep their shape.

An item has at most one label. Something with more than one, such as a sequence diagram's
frame with its kind and its condition, is several items, with the shape first.

A backend with a look of its own draws an item from its role, shape, box and route, and
ignores its parts.

### Roles and items

A role is the diagram's package name, a dot, and the part, such as `gitgraph.commit`,
`quadrant.point` or `treeview.file`. Each diagram package exports its roles as constants.

A swimlane diagram's items keep a flowchart's roles, so an override for `flowchart.node`
reaches them too, and its lanes are `swimlane.lane`. Flowcharts and state, class, use case
and agent flow diagrams name an edge's label `*.edge-label`. Class and entity relationship
diagrams draw the dividers of a box as items of their own, `class.divider` and
`er.divider`, which take only the stroke color the author set. Where an edge crosses the
border of a fill the author set, a diagram draws a casing under it as a `Mark` of its own,
`*.casing`, in flowcharts and swimlane, state, agent flow, block, C4, use case and entity
relationship diagrams.

The other diagrams draw these items.

| Pele draws | Items |
|---|---|
| sequence: a participant, at the head and again at the foot of its lifeline | `Node`, `sequence.actor`, with its kind as its shape (`rect` for a participant). A figure's head and limbs, a database's lid and a queue's end are parts, the lines `StrokeOnly`. |
| sequence: a lifeline | `Mark`, `sequence.lifeline`, one solid path |
| sequence: a message | `Edge`, `sequence.message`, a straight or looped path with markers of Mermaid's arrow kinds. The circles of a central connection are `FillOnly` parts. Its label is a `Text` item, `sequence.message-label`. |
| sequence: an activation | `Mark`, `sequence.activation`, a box |
| sequence: a note | `Node`, `sequence.note` |
| sequence: a loop, alt or opt frame | `Group`, `sequence.frame`. Each dashed divider is a `Mark`, `sequence.divider`, since a part takes its dash from its item's style. The tab and kind are a `Text` item, `sequence.frame-kind`, with the tab as a part. Each condition is a `Text` item, `sequence.condition`. |
| sequence: a rect block, a box of participants | `Group`, `sequence.rect` or `sequence.box`, filled with the theme's alternate surface at half its opacity unless the author gave a fill |
| sequence: an autonumber | `Node`, `sequence.number`, a rounded box with its label in the background color |
| sequence: a destroyed participant's cross | `Mark`, `sequence.destroy` |
| pie: a slice | `Mark`, `pie.slice`, a path of arcs filled with `style.Series(i)` |
| pie: a slice's percentage | `Text`, `pie.slice-label`, in the background color on the slice and the text color outside it |
| a chart's legend entry (pie, XY, radar) | `Node`, with its swatch as a part (a box with radius 2) and its label |
| XY: a series | `Mark`, `xychart.bars` (a box per bar) or `xychart.line` (its path, with its dots as `FillOnly` parts) |
| a chart's turned axis title (XY, quadrant) | `Text`, with `Rotate` at −90 |
| radar: the graticule, the spokes | `Mark`, `radar.graticule` (a ring per part) and `radar.axes` |
| radar: a curve | `Mark`, `radar.curve`, filled with `Series(i)` at 0.2, with round joins |
| quadrant: a quadrant, a point | `Node`, `quadrant.quadrant`. `Mark`, `quadrant.point`, a circle with its label as a `Text` item. |
| sankey: a node, a band | `Node`, `sankey.node`. `Mark`, `sankey.link`, filled at 0.4. |
| sankey: a label and its value in another color | two `Text` items, `sankey.label` and `sankey.value`, placed by the measure of the whole |
| treemap: a section, a leaf | `Group`, `treemap.section`, tinted at 0.12. `Node`, `treemap.leaf`. A value is a `Text` item. |
| venn: a set, a styled overlap | `Mark`, `venn.set`, a circle at 0.2. `Mark`, `venn.overlap`, an outline of arcs. |
| mindmap: a node, a branch | `Node`, `mindmap.node` or `mindmap.root`, with its shape from `diagram/internal/draw`. A node without a shape is a stadium filled with `Series(i)` at 0.22, or has no parts for a leaf. `Edge`, `mindmap.edge`, in `Series(i)`. A branch has no group, and each of its items has the tag `section-N`. |
| architecture: a group, a service, a junction | `Group`, `architecture.group`, tinted with `SurfaceAlt` at 0.5. `Node`, `architecture.service`, a rounded square with its title below. `Node`, `architecture.junction`, a dot. |
| an icon Pele draws itself (architecture, tree view) | `Mark`, `architecture.icon` or `treeview.icon`, after the item it belongs to. It's read from Pele's path data with `scene.ParsePath` and stroked round, since a part has no stroke of its own. An icon the host draws is the item's `Picture`. |
| C4: a boundary, an element, a relation | `Group`, `c4.boundary` (dashed) or `c4.deployment`, with its heading as start-aligned `Text` items. `Node`, `c4.element`, a person, a box or a cylinder, dashed when external. `Edge`, `c4.rel`, with its label and technology as `Text` items on a patch. Each one's kind is in `Tags`. |
| block: a composite, a block | `Group`, `block.composite`. `Node`, `block.block`, with Pele's shape or `block-arrow`. |
| wardley: a component, its inertia, a pipeline, a trend | `Node`, `wardley.component`, with its caption as a `Text` item, `wardley.label`. `Mark`, `wardley.inertia`. `Group`, `wardley.pipeline`, and its dashed `Mark`, `wardley.pipeline-line`. `Edge`, `wardley.trend`, and `Mark`, `wardley.trend-target`. |
| railroad: a rule's track, a box | `Mark`, `railroad.track`, of lines and arcs. `Node`, `railroad.terminal` (rounded to half its height), `railroad.nonterminal` or `railroad.special`. The marks around a special box are `Text` items, `railroad.special-mark`. |
| ishikawa: the spine, a category | `Edge`, `ishikawa.spine`. `Edge`, `ishikawa.bones`, a category's bone and twigs as one path. `Node`, `ishikawa.category`. Each cause is a `Text` item, `ishikawa.cause`. In a narrow host it's drawn downward as an outline joined by `ishikawa.link` lines. |
| cynefin: a domain, the boundaries | `Mark`, `cynefin.region`, filled with `Series(i)` at 0.14. Confusion's is a dashed ellipse over a `cynefin.backdrop` of the background. `Mark`, `cynefin.boundary`, dashed wavy curves, and `cynefin.cliff`. `Group`, `cynefin.domain`, with its name as its label and its items as `Node`s, `cynefin.item`. `Edge`, `cynefin.transition`, one quadratic curve. |
| event modeling: a lane, a frame, a relation | `Group`, `eventmodeling.lane`. A `Node` for each frame, with its kind as its role (`eventmodeling.command`, `eventmodeling.event`…), tinted with `Series(i)` at 0.22 over a `Shade` box. `Edge`, `eventmodeling.relation`. |
| tree view: an entry, a guide | `Node`, `treeview.directory` or `treeview.file`, with its label starting at its point and a highlight as a rounded part in `Accent` at 0.14. `Mark`, `treeview.guide`, one path per directory. |
| info | `Text` items, `info.title` and `info.version`. Where Pele draws its own name and version, limu draws "limu" and the version the build records (`info.Version`). |

These diagrams needed two things flowcharts don't. Labels can be aligned at their start or
end with `Align`, which C4, class, entity relationship, event modeling, journey, kanban,
mindmap, packet, railroad, requirement, sankey, tree view, treemap, wardley and XY diagrams
use. Labels can be turned with `Rotate`, as are the axis labels of XY and quadrant charts
and wardley diagrams (−90°), a git graph's commit labels (±45°), and a swimlane diagram's
lanes when their names run sideways.

### Markers

The scene keeps a table of the marker types it knows, in `scene/marker.go`. For each type,
it records how far an edge stops short of its end to leave room for the marker, and the
marker's outline as parts drawn from its tip and direction. Pele's flowchart markers are in
the table itself. A diagram with markers of its own adds them from an init function in a
file of its own (`scene/markers_er.go`), under names with the diagram's prefix
(`"er.zero_or_more"`). An end with no marker has the empty type, whatever the model calls
it, so `"none"` and `"arrow_open"` are not marker types.

A marker's parts are painted in the color of the edge's line, whatever the style's fill, as
Pele fills them. They are filled without the stroke's opacity and stroked with it
(`style.Resolved.Marker`). `FillOnly` fills a part in that color, `FillAndStroke` also
strokes it, `StrokeOnly` only strokes it, and `Hollow` fills it with the background and
strokes it, so the line beneath doesn't show through. A marker on a dashed edge is drawn
solid, as Pele draws it. It takes the edge's caps, and the edge's joins unless its type has
a join of its own (`MarkerType.Join`), as Pele gives class diagrams' triangles and diamonds
round ones.

## Style

Style has three levels, from the least a host does to the most.

1. A **theme** (`style.Theme`) holds the colors and measures every diagram takes its look
   from, by token. The tokens are `Bg`, `Fg`, `Muted`, `Line`, `Surface`, `SurfaceAlt`,
   `Border`, `Accent`, `Critical`, eight series, a corner radius and a stroke width. The svg
   package writes them as CSS variables such as `--limu-surface`, with the theme's colors as
   fallbacks. `style.Default()` is Pele's light theme, and `style.Kohu()` and
   `style.KohuDark()` are limu's own light and dark themes.
2. **Overrides** (`style.Overrides`) lay a `style.Style` for a role over the diagram's own
   style for its parts. Whatever a style leaves unset comes from the level beneath.
3. A backend's **own drawing** replaces how it draws an item, and can still call the
   default. It belongs to the backend, since each draws with its own tools. The svg
   package's `Options.Draw` writes markup. It can write the default's pieces with the
   `Writer`'s `Item`, `Parts`, `Ends`, `Picture` and `Label`, and colors at their opacities
   with `PaintAttr` and `Opacity`. It receives a `style.Style` whose paints aren't settled,
   so theme colors can be written as CSS variables. limumygo's `Options.Draw` has the same
   pieces on its `Painter` and receives a `style.Resolved`, since MyGo draws with colors.
   Icons and images are also hooks of the backends, the svg package's `IconMarkup` and
   limumygo's `DrawIcon` and `DrawImage`.

A part's style cascades from the theme's measures, through the diagram's own style for the
part and the overrides for its role, to the author's style, what the author set in the
diagram's text with style and `classDef` lines and a palette. The author's style is on top,
so its colors, a palette's among them, win over a host's overrides. The fill and stroke
opacities (`FillOpacity`, `StrokeOpacity`) cascade separately from the paints, as CSS
cascades fill-opacity separately from fill. So a fill the author sets on a part the diagram
draws at some opacity is drawn at that opacity. Where Pele draws a group in a translucent
fill of its own unless the author fills it, as a flowchart's subgraph or a treemap's
section, the group's own style keeps the translucency and the author's style gets the full
opacity (`css.Opaque`), so the decision is the author's.

A host whose look is restricted to its design tokens can't have the author's colors win
over them. It sets `Look.ThemeOnly`, and the cascade leaves the author's style out: its
paints, opacities, widths, dashes, caps, joins and radius, the palette's colors among them.
It also leaves out what a diagram set only because the author filled something, the
`Ground` and `TextGround` picked on that fill and the darker or lighter `Shade` of its
stripes, and the backends don't draw the casings laid under edges that cross such a fill
(`Look.Draws`). `OnFill` still picks the color of text on a fill an override sets, since
overrides are the host's. The switch moves nothing, so the weight, slant and size of text
the author set stay, as layout measured them. The svg package still writes the classes the
author named, which a page's own CSS may style.

The switch can't undo what the author's text decided in layout.

- What the author set that changes a size stays, since layout placed things by it. A
  quadrant chart's point keeps the radius its author gave it, and its label keeps the room
  it left for the width of the point's stroke, though the stroke isn't drawn.
- Where a diagram sets `OnFill` because the author's fill is one ink picks a color on, it
  stays set, so a part the author filled picks the color of its text on a fill an override
  sets, where the same part with no fill of the author's keeps the theme's text color.

A style also says how a stroked line ends and turns, with its `Cap` (butt, round or square)
and its `Join` (miter, round or bevel), as SVG's stroke-linecap and stroke-linejoin do. They
change how a line looks but not where anything is, so they're style. Left unset at every
level, a line ends flat and its corners are mitred, as in SVG. Each diagram sets them in its
own style where Pele does. Most diagrams' edges end round, since Pele draws them in a group
with round caps, and a few shapes such as a gantt milestone turn their corners round. The
edges of mindmaps, journeys, timelines, wardley, ishikawa and event modeling diagrams, and
a cynefin diagram's transitions, end flat, since Pele draws them with no cap. limu reads an
author's `stroke-linecap` and `stroke-linejoin` in `style` and `classDef` lines, as Pele
passes them on to the browser. The svg package writes them where they're set. limumygo
passes them, with SVG's initial miter limit of 4 and the style's dashes, to MyGo, which
strokes them as SVG does.

A fill the author sets can be dark, and text and lines drawn in the theme's colors would be
lost on it. Pele 1.12 picks a color for what lies on such a fill, the theme's foreground or
background, whichever stands out more against it, and limu keeps that choice in style, since
it changes no position. A diagram says only what lies on a fill, and the style picks the
color when the scene is drawn. `OnFill` marks a part whose text is set on its own fill.
`Ground` is the fill under a part that lies inside another part's fill, as an edge inside a
group, and its stroke and text take the color picked on it. What such a part paints
`Hollow`, as an open marker, is filled with the ground, which `Resolved.Hollow` gives.
`TextGround` is the fill under a part's text alone. A color the author or an override sets
always wins. A diagram sets a ground only on a fill Pele's `ink` picks a color on, an opaque
enough fill whose opacities can be read, and `css.Inks` decides that from the author's
declarations as Pele reads them. An edge that crosses the border of a fill gets a casing
instead, an item drawn under it in the background's color and four units wider, as Pele's
`edgeCasing` draws one, so that the edge stands out where it runs over the fill.
`draw.FillUnder` finds which fill holds an edge, and `draw.Casing` makes the casing.

A palette's color can be dark too. Where Pele 1.13 gives a label on a series the color its
ink picks on the palette's color, as for a pie's percentages, a git graph's branch names,
a timeline's sections and periods and a treemap's labels, limu sets the palette's color as
the label's `TextGround`, and the style picks the color on it. `Palette.Ground` gives that
color on a series where Pele's ink would pick one.

limumygo draws what the svg package writes, but not in every way as a browser draws SVG.

- MyGo has no group to draw at an opacity, so an item's opacity is applied to each color
  it's drawn in. Where an item's parts overlap, the one below shows through.
- A scene is zoomed and panned with `Options.Scale` and the point `Paint` draws it at, not
  with a transform on the painter.
- A radius too large for a box becomes half the box's smaller side, both ways, where SVG
  would make a narrow box's corners elliptical.
- On macOS, MyGo curves a box's corners as Apple does, not as arcs.
- MyGo rounds a box's edges to whole device pixels, while a path is drawn where it falls.
- Subscript and superscript are set at the size layout measured them at, a fifth of the
  size lower or a third of it higher, where a browser shifts them as its fonts say. An
  underline is a filled bar under the span.

## Porting from Pele

Parsing, layout and the geometry of shapes are ported from Pele function for function.
Every diagram type Pele draws is ported. When both measure text with the same table of
Arial's advances (`text.Arial`, Pele's `metricsMeasurer`), limu lays out what Pele does to
the last bit.

Where JavaScript's meaning differs from Go's, the port keeps JavaScript's.

- Strings are counted in UTF-16 code units.
- `\s`, `trim` and `toLowerCase` work as in JavaScript (`internal/chars`). A capital sigma
  that ends a word lowers to a final sigma, by Unicode's Final_Sigma condition.
- `Math.round` rounds halves up, and `Math.hypot` is V8's (`internal/jsmath`).
- JSON is read as V8's `JSON.parse` reads it, with an object's keys in JavaScript's order
  (`internal/jsjson`, for sequence and use case diagrams).
- Products stay apart from the sums they're in. On arm64, and on amd64 at `GOAMD64=v3`, Go
  fuses a product and the sum it's in into one multiply-add, rounded once, and JavaScript
  never does. A product that must stay apart is written `float64(x*y)`, as in the sankey,
  gantt, state and use case diagrams and the cloud shape of `diagram/internal/draw`. The
  arithmetic in `scene` that has no counterpart in Pele, such as the cubic curves of an arc
  (`scene/path.go`) and `Path.Scaled`, is free to fuse.

Pele receives a JavaScript string, which the browser decoded from UTF-8, but a Go string can
hold bytes that aren't UTF-8. Before anything reads a diagram's text, `chars.Decode`
replaces those bytes as a browser's decoder does, each maximal subpart of an ill-formed
sequence with one U+FFFD, so limu lays out the U+FFFD Pele would receive. A lone surrogate,
which a JavaScript string can hold, appears in a Go string as the three bytes of its WTF-8
form, so it reads as three U+FFFD. The `limu` package's tests check this for every diagram
type, and the text package's fixture checks that U+FFFD is measured as Pele measures it. The
oracle's suites leave out inputs with a lone surrogate, since a Go string can't hold one to
compare with.

The diagrams' trigonometry is V8's too. `jsmath.Sin`, `Cos`, `Atan2`, `Acos`, `Asin` and
`Log10` are ported from the fdlibm functions in V8's `src/base/ieee754.cc`, with products
fused where clang fuses them when it builds Node for arm64. Go's `math` package gives
different last bits for a good share of inputs, and so does a V8 built without fused
multiply-adds, as on x86-64. V8's `Math.pow` calls the C library's `pow`, which differs from
platform to platform, so limu doesn't copy it. It needs only the powers Pele takes. `Pow10`
gives whole powers of ten, `x ** 2` is `x*x` as V8 computes it, and sankey's six pulls of
0.99 to a power are written out as V8 gives them.

Where Mermaid hands a diagram to a library, Pele often lays it out its own way, and limu
ports that. Architecture diagrams go on a grid where Mermaid uses a force-directed solver,
and C4 and block diagrams have their own placing and routing. Cynefin diagrams' wavy
boundaries are seeded from the diagram's `seed` setting, or else from a hash of `pele`, the
id prefix Pele renders with by default, since limu writes no ids.

### What the diagrams share

What more than one diagram uses lives under `diagram/internal`, where hosts can't reach it,
as Pele keeps it under `src/layout`, `src/svg` and `src/diagrams/common`.

- `graphs` has the layered, compound and swimlane layouts, Pele's `src/layout`. It's named
  `graphs`, not `graph`, because the diagrams on the layered layout keep Pele's local
  variable `graph`, which would hide the package.
- `draw` has the geometry of shapes and edges, Pele's `svg/shapes.ts`, `svg/edges.ts` and
  `svg/cluster.ts`.
- `edit` records the edits preprocessing makes to a diagram's text, as Pele's `Edit` does,
  so that an error is placed where it is in the text as written, not in the text the
  parser read.
- `css` reads what the author sets with `classDef` and `style` lines, as Pele's
  `resolveStyle` does. It belongs to the diagrams rather than to `style`, because the
  weight, slant and size of text the author sets are inputs to layout.
- `common` is Pele's `diagrams/common`. It fits a diagram to the host's width, picks the
  curve the routing asks for (`RoutingCurve`), and handles labels (plain, fitted, cut to fit
  and literal) and a diagram's title. It also has generic types and class lists, the icons a
  host can draw and the glyphs drawn for them, the lexer and reader of the Langium grammars
  with their shared tokens and `AccDescr`, the scanning helpers of the hand-written Jison
  lexers such as `WordAt`, the indented outlines of kanban boards and mindmaps, and the
  errors of a diagram's text. `ParsePrepared` runs a diagram's parser and places its
  errors in the text as written, as Pele's `locatingIn` does, through `edit`.

`layout.Options.Routing` reaches the diagrams on the layered layout, which are flowcharts
and swimlane, agent flow, state, class, entity relationship, requirement and use case
diagrams. The others route their edges as Pele does.

### Where limu differs

A few differences from Pele are on purpose, or known and left alone.

- Pele writes the author's `font-family`, `letter-spacing`, `word-spacing` and
  `text-decoration` on text, and in treemaps and venn diagrams a weight or size it didn't
  measure the text in. limu reads only the weight, slant and size, and only where layout
  measures with them, because text drawn differently from how it was measured wouldn't fit
  the room layout gave it.
- Pele writes a sankey diagram's label and value as one text, with the value in a span of
  another color. limu makes them two items, since a label has one color. The label starts
  where the whole starts and the value ends where it ends, placed by the measure of the
  whole. With a measurer that kerns, the gap between them isn't quite Pele's.
- A link's host outside ASCII is lowercased and written in Punycode without the whole of
  UTS #46 (`internal/url`). Its other mappings, such as those of ligatures and combining
  marks, aren't made, so a few such hosts come out differently from Node's. Since Pele 1.12
  hands a link with its percent escapes to the URL parser, such a host can be written in
  escapes too, as `https:%E2%80%8Bx.y`, whose zero-width space Node drops and limu doesn't.
- Pele passes a palette's color on to the browser as it was written, once it has checked that
  it is a color and reads only Pele's own variables. limu reads hex codes, named colors,
  `rgb()`, `rgba()`, `hsl()`, `hsla()`, `transparent` and `currentColor`. A color that
  depends on the page, as `var(--pele-accent)`, `color-mix()` and `light-dark()`, and one
  in a space limu doesn't convert, as `oklch()`, `lab()`, `hwb()` and `color()`, leaves its
  series in the theme's color.
- Pele picks the color of text on a fill from its own two colors, and limu from the theme's
  foreground and background. With the default theme they're the same, and with another
  theme a fill near the middle may take the other one.

## Testing

`./scripts/verify.sh` runs `go vet`, `gofmt` and the tests in limu's module and in
limumygo's. It downloads the fixtures first. Once they and limumygo's dependencies are
downloaded, it works offline. CI runs it on
amd64 with `GOAMD64` at v1 and at v3, and on arm64, because a product that should stay apart
from a sum only fails where Go fuses it. On Linux, the limumygo tests need Pango
(`libpangocairo-1.0-0`), since MyGo sets text with it there.

### The oracle

The tests compare with fixtures written from Pele's own sources by
[pele-oracle](https://github.com/firede/pele-oracle), which limu and
[limu-rs](https://github.com/firede/limu-rs) share. It runs Pele's TypeScript with Node,
over the cases of each of its suites, and writes one fixture for each suite, `x.json.gz` for
the suite `x`. Each of its releases holds the fixtures of one version of Pele in an archive.

```sh
./scripts/fixtures.sh
```

`fixtures.toml` pins a release by its tag and the SHA-256 of its archive. The script
downloads the archive, checks it, and unpacks it into `testdata/pele/<tag>`, which git
ignores. It does nothing once the fixtures are there, and the tests then run offline, without
Node. The fixtures are about 46 MB, and they are kept out of the repository so that the
module a program downloads to build with limu holds none of them.

A test reads a fixture by its suite's name, as `fixture.Load(t, "flowchart", &v)`. Where the
fixtures aren't downloaded, as in the copy of the module that Go keeps for a program that
requires limu, the test is skipped. `verify.sh` downloads them before it runs the tests, so
that it skips none.

A change to a suite is made in pele-oracle. To try fixtures that aren't released yet, write
them there and set `LIMU_FIXTURES` to the folder that holds them.

```sh
LIMU_FIXTURES=../pele-oracle/out go test ./...
```

Once pele-oracle releases them, `fixtures.toml` pins the new tag and its SHA-256.

Most diagrams' tests compare what Pele's SVG draws, read back as one line per thing drawn,
with lines written from limu's scene. A fixture of drawings, that of a suite named
`x-render`, holds the lines of its first cases (`fixture.FullCases`, the same as `FULL` in
pele-oracle's `run.mjs`) and a digest of
the lines of each case after them, and a test compares the digest of the lines it writes.
Some tests read Pele's lines through limu's own code first, as for the author's style or the
arcs of a path, and give that reading to `Drawings.Diff`. Their suite keeps in full, beside
the digest, each line the reading changes, and the reading must change no other line. A
reading may drop a kept line where limu writes nothing in its place, as a test drops Pele's
`series` line for a palette color limu leaves unset.

The tests of the eight diagrams with a palette check that the scene carries exactly the
palette Pele set. Each lays the diagram out twice, with its configuration and without its
theme variables, and `pelesvg.ReadPalette` compares the two scenes item by item. Only the
author's paints and a label's `TextGround` may differ. Each item drawn in a series has the
palette's color in its author's style, in the field the series is drawn in and at the
series' opacity, unless the author's own style sets that field, and the color is the same
in every item of the series. From that it writes one `series N color` line for each series
the scene draws something in, which is compared with Pele's `series` lines read through
limu's reading of the color, and the other lines are written from the scene without the
palette, with the author's own style. The switch is checked in `themeonly_test.go` and in
limumygo's tests, which draw diagrams with style lines, classes, casings and palettes with
`ThemeOnly` set and compare them with the same diagrams without those lines.
To find which line differs from a digest, pele-oracle's `./scripts/oracle.sh --full` also
writes every case's lines beside the fixture in its `out/`, and a test run with
`LIMU_FIXTURES` set to that folder names the line. The fixture is still what the tests
compare with. The render suites of pie charts, treemaps and flowcharts include cases with a
padding of 0, 2.5 and 20.

Those tests write where Pele puts a label's text from the scene's point and alignment, so
they check the scene but not how a backend draws it. The `svg` suite checks the svg
package. It has Pele lay labels out and write them with `labelSvg` and `leftLabelSvg`, and
reads back where each run of text is placed and what it's anchored by. The svg package's
test writes the same labels as Middle and Start items and reads its own SVG the same way.
A line of text is anchored at its point and its spans follow one another, so where it
starts or ends doesn't hang on the widths its text was measured at. Only a line with an icon
is placed span by span. limumygo's test of the same draws a label measured wider than its
fonts draw it, since its golden images measure with the fonts they draw with.

Pele writes what's inside a node or a group relative to the group's origin, while the scene
holds every position on the page, and a number moved from one to the other can round the
other way at two decimals. A suite that needs it has the oracle's hooks make Pele write
its numbers in full, for the suite to move as the scene's are moved and round as Pele does.
The hooks also write where a label and a marker are before Pele's own markup for each, so
that a suite reads them as the scene holds them. pele-oracle's documents say what its hooks
patch into Pele's sources.

The outlines of `diagram/internal/draw` are compared with Pele's number for number where
Pele draws with lines and curves. A circle, an ellipse, a box with corners of its own and a
path with an arc are drawn by a `scene.Path` in cubic curves that only come close, so they
are compared as figures, within a tolerance.

The port follows Pele 1.13.0, commit `3a2f075`. Each fixture records the version and commit
it was written from, and the architecture and Node version that wrote it. The tests read
fixtures with `fixture.Load`, which fails on a fixture written from another version or
commit of Pele, or on one with an empty list at its top level, as a suite that found no
cases would write. Numbers JSON can't express, such as NaN and negative zero, are written
with `fixture.Number` and read with `fixture.Float`.
