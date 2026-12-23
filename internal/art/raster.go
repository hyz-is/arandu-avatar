package art

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// The pictures are drawn on a square of side `size`, and RenderPNG lays that
// square on a canvas of any side.
//
// RenderPNG reads the SVG that Render wrote and draws it again as pixels, so the
// two cannot disagree about a picture: there is one drawing, and the PNG is the
// form of it for a screen that has no SVG (a native application). It understands
// exactly what this package writes -- rect, circle, ellipse, polygon, path, text,
// g, and a vertical linearGradient -- and refuses anything else, so a style added
// to Render that uses another element fails its test instead of drawing wrongly.

// MinPNG and MaxPNG bound the side of a PNG, in pixels.
const (
	MinPNG = 16
	MaxPNG = 1024
)

// ErrPNGSide is a side outside MinPNG..MaxPNG.
var ErrPNGSide = errors.New("art: the side of a picture is between 16 and 1024 pixels")

// RenderPNG draws the picture as a PNG of px by px pixels.
func RenderPNG(style Style, in Input, px int) ([]byte, error) {
	if px < MinPNG || px > MaxPNG {
		return nil, ErrPNGSide
	}
	r := &raster{
		img:   image.NewNRGBA(image.Rect(0, 0, px, px)),
		scale: float64(px) / size,
		defs:  map[string]gradient{},
	}
	if err := r.draw(Render(style, in)); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&out, r.img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// affine is x' = a*x + c*y + e, y' = b*x + d*y + f.
type affine [6]float64

var identity = affine{1, 0, 0, 1, 0, 0}

// then is the transform that applies o first and m after it.
func (m affine) then(o affine) affine {
	return affine{
		m[0]*o[0] + m[2]*o[1], m[1]*o[0] + m[3]*o[1],
		m[0]*o[2] + m[2]*o[3], m[1]*o[2] + m[3]*o[3],
		m[0]*o[4] + m[2]*o[5] + m[4], m[1]*o[4] + m[3]*o[5] + m[5],
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

type point struct{ x, y float64 }

type stop struct {
	at float64
	c  color.NRGBA
}

// gradient is a top-to-bottom gradient over the box of the shape it fills.
type gradient []stop

type raster struct {
	img   *image.NRGBA
	scale float64
	defs  map[string]gradient
}

func (r *raster) draw(svg string) error {
	dec := xml.NewDecoder(strings.NewReader(svg))
	stack := []affine{identity}
	var grad string
	var gradStops gradient
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			a := attrs(t)
			m := stack[len(stack)-1]
			if tr, ok := a["transform"]; ok && t.Name.Local != "svg" {
				o, err := parseTransform(tr)
				if err != nil {
					return err
				}
				m = m.then(o)
			}
			switch t.Name.Local {
			case "svg", "defs":
			case "g":
				stack = append(stack, m)
				continue
			case "linearGradient":
				grad, gradStops = a["id"], nil
				if a["x1"] != "0" || a["x2"] != "0" || a["y1"] != "0" || a["y2"] != "1" {
					return errors.New("art: only a top-to-bottom gradient is drawn")
				}
			case "stop":
				c, err := parseColour(a["stop-color"])
				if err != nil {
					return err
				}
				at, err := strconv.ParseFloat(a["offset"], 64)
				if err != nil {
					return err
				}
				gradStops = append(gradStops, stop{at: at, c: c})
			case "text":
				text, err := textOf(dec)
				if err != nil {
					return err
				}
				if err := r.text(a, text); err != nil {
					return err
				}
				continue
			case "rect", "circle", "ellipse", "polygon", "path":
				if err := r.shape(t.Name.Local, a, m); err != nil {
					return err
				}
			default:
				return fmt.Errorf("art: cannot draw <%s>", t.Name.Local)
			}
			// Elements that hold no children push nothing; the matching end
			// tag below must not pop either.
			if t.Name.Local != "svg" && t.Name.Local != "defs" {
				stack = append(stack, m)
			} else {
				stack = append(stack, stack[len(stack)-1])
			}
		case xml.EndElement:
			if t.Name.Local == "linearGradient" {
				r.defs[grad] = gradStops
			}
			stack = stack[:len(stack)-1]
		}
	}
}

func attrs(t xml.StartElement) map[string]string {
	out := make(map[string]string, len(t.Attr))
	for _, a := range t.Attr {
		out[a.Name.Local] = a.Value
	}
	return out
}

func textOf(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			return b.String(), nil
		}
	}
}

func num(a map[string]string, key string) (float64, error) {
	v, ok := a[key]
	if !ok {
		return 0, nil
	}
	return strconv.ParseFloat(v, 64)
}

func nums(a map[string]string, keys ...string) ([]float64, error) {
	out := make([]float64, len(keys))
	for i, k := range keys {
		v, err := num(a, k)
		if err != nil {
			return nil, fmt.Errorf("art: %s: %w", k, err)
		}
		out[i] = v
	}
	return out, nil
}

func parseColour(s string) (color.NRGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("art: colour %q is not #rrggbb", s)
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, err
	}
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 0xff}, nil
}

func parseTransform(s string) (affine, error) {
	m := identity
	for _, part := range strings.Split(s, ")") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, args, ok := strings.Cut(part, "(")
		if !ok {
			return m, fmt.Errorf("art: transform %q", s)
		}
		var v []float64
		for _, f := range strings.Fields(strings.ReplaceAll(args, ",", " ")) {
			n, err := strconv.ParseFloat(f, 64)
			if err != nil {
				return m, err
			}
			v = append(v, n)
		}
		switch strings.TrimSpace(name) {
		case "translate":
			if len(v) != 2 {
				return m, fmt.Errorf("art: transform %q", s)
			}
			m = m.then(affine{1, 0, 0, 1, v[0], v[1]})
		case "rotate":
			if len(v) != 1 && len(v) != 3 {
				return m, fmt.Errorf("art: transform %q", s)
			}
			sin, cos := math.Sincos(v[0] * math.Pi / 180)
			rot := affine{cos, sin, -sin, cos, 0, 0}
			if len(v) == 3 {
				rot = affine{1, 0, 0, 1, v[1], v[2]}.then(rot).then(affine{1, 0, 0, 1, -v[1], -v[2]})
			}
			m = m.then(rot)
		default:
			return m, fmt.Errorf("art: cannot draw the transform %q", name)
		}
	}
	return m, nil
}

// shape draws one element: its fill, then its stroke.
func (r *raster) shape(name string, a map[string]string, m affine) error {
	var subpaths [][]point
	var box [4]float64 // x0, y0, x1, y1 in the element's own space, for a gradient
	var err error
	switch name {
	case "rect":
		subpaths, box, err = r.rect(a, m)
	case "circle":
		subpaths, box, err = r.ellipse(a, m, true)
	case "ellipse":
		subpaths, box, err = r.ellipse(a, m, false)
	case "polygon":
		subpaths, box, err = r.polygon(a, m)
	case "path":
		subpaths, box, err = r.path(a, m)
	}
	if err != nil {
		return err
	}
	if fill := a["fill"]; fill != "none" {
		src, err := r.source(fill, box, m)
		if err != nil {
			return err
		}
		r.fill(subpaths, src)
	}
	if stroke := a["stroke"]; stroke != "" && stroke != "none" {
		c, err := parseColour(stroke)
		if err != nil {
			return err
		}
		w, err := num(a, "stroke-width")
		if err != nil {
			return err
		}
		if a["stroke-linecap"] != "round" {
			return errors.New("art: only a round stroke cap is drawn")
		}
		r.fill(r.stroke(subpaths, w*r.scale*math.Sqrt(math.Abs(m[0]*m[3]-m[1]*m[2]))), &image.Uniform{C: c})
	}
	return nil
}

// source is what a fill paints with: a colour, or a gradient over the box.
func (r *raster) source(fill string, box [4]float64, m affine) (image.Image, error) {
	if id, ok := strings.CutPrefix(fill, "url(#"); ok {
		g, ok := r.defs[strings.TrimSuffix(id, ")")]
		if !ok || len(g) < 2 {
			return nil, fmt.Errorf("art: no gradient %q", fill)
		}
		_, y0 := m.apply(box[0], box[1])
		_, y1 := m.apply(box[0], box[3])
		return &vertical{y0: y0 * r.scale, y1: y1 * r.scale, stops: g}, nil
	}
	c, err := parseColour(fill)
	if err != nil {
		return nil, err
	}
	return &image.Uniform{C: c}, nil
}

// fill paints the subpaths, each wound the same way so that two that overlap add
// up and never cancel.
func (r *raster) fill(subpaths [][]point, src image.Image) {
	b := r.img.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	for _, sp := range subpaths {
		if len(sp) < 3 {
			continue
		}
		pts := sp
		if area(pts) < 0 {
			pts = make([]point, len(sp))
			for i := range sp {
				pts[len(sp)-1-i] = sp[i]
			}
		}
		z.MoveTo(float32(pts[0].x), float32(pts[0].y))
		for _, p := range pts[1:] {
			z.LineTo(float32(p.x), float32(p.y))
		}
		z.ClosePath()
	}
	z.DrawOp = draw.Over
	z.Draw(r.img, b, src, b.Min)
}

func area(pts []point) float64 {
	var s float64
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		s += p.x*q.y - q.x*p.y
	}
	return s / 2
}

// vertical is a gradient from y0 to y1, in pixels.
type vertical struct {
	y0, y1 float64
	stops  gradient
}

func (v *vertical) ColorModel() color.Model { return color.NRGBAModel }
func (v *vertical) Bounds() image.Rectangle { return image.Rect(-1<<20, -1<<20, 1<<20, 1<<20) }
func (v *vertical) At(_, y int) color.Color {
	t := 0.0
	if v.y1 != v.y0 {
		t = (float64(y) + 0.5 - v.y0) / (v.y1 - v.y0)
	}
	t = math.Max(0, math.Min(1, t))
	prev := v.stops[0]
	if t <= prev.at {
		return prev.c
	}
	for _, s := range v.stops[1:] {
		if t <= s.at {
			k := (t - prev.at) / (s.at - prev.at)
			return color.NRGBA{
				R: lerp(prev.c.R, s.c.R, k), G: lerp(prev.c.G, s.c.G, k), B: lerp(prev.c.B, s.c.B, k), A: 0xff,
			}
		}
		prev = s
	}
	return prev.c
}

func lerp(a, b uint8, k float64) uint8 {
	return uint8(math.Round(float64(a) + (float64(b)-float64(a))*k))
}

func (r *raster) device(m affine, x, y float64) point {
	x, y = m.apply(x, y)
	return point{x * r.scale, y * r.scale}
}

func (r *raster) rect(a map[string]string, m affine) ([][]point, [4]float64, error) {
	v, err := nums(a, "x", "y", "width", "height", "rx", "ry")
	if err != nil {
		return nil, [4]float64{}, err
	}
	x, y, w, h, rx, ry := v[0], v[1], v[2], v[3], v[4], v[5]
	if _, ok := a["ry"]; !ok {
		ry = rx
	}
	rx, ry = math.Min(rx, w/2), math.Min(ry, h/2)
	box := [4]float64{x, y, x + w, y + h}
	if rx == 0 || ry == 0 {
		return [][]point{{r.device(m, x, y), r.device(m, x+w, y), r.device(m, x+w, y+h), r.device(m, x, y+h)}}, box, nil
	}
	var pts []point
	steps := max(6, int(math.Max(rx, ry)*r.scale/2))
	corner := func(cx, cy, from float64) {
		for i := 0; i <= steps; i++ {
			s, c := math.Sincos((from + 90*float64(i)/float64(steps)) * math.Pi / 180)
			pts = append(pts, r.device(m, cx+rx*c, cy+ry*s))
		}
	}
	corner(x+w-rx, y+ry, -90)
	corner(x+w-rx, y+h-ry, 0)
	corner(x+rx, y+h-ry, 90)
	corner(x+rx, y+ry, 180)
	return [][]point{pts}, box, nil
}

func (r *raster) ellipse(a map[string]string, m affine, circle bool) ([][]point, [4]float64, error) {
	v, err := nums(a, "cx", "cy", "r", "rx", "ry")
	if err != nil {
		return nil, [4]float64{}, err
	}
	cx, cy, rx, ry := v[0], v[1], v[3], v[4]
	if circle {
		rx, ry = v[2], v[2]
	}
	steps := max(24, int(math.Max(rx, ry)*r.scale*math.Pi/2))
	pts := make([]point, steps)
	for i := range pts {
		s, c := math.Sincos(2 * math.Pi * float64(i) / float64(steps))
		pts[i] = r.device(m, cx+rx*c, cy+ry*s)
	}
	return [][]point{pts}, [4]float64{cx - rx, cy - ry, cx + rx, cy + ry}, nil
}

func (r *raster) polygon(a map[string]string, m affine) ([][]point, [4]float64, error) {
	fields := strings.Fields(strings.ReplaceAll(a["points"], ",", " "))
	if len(fields) < 6 || len(fields)%2 != 0 {
		return nil, [4]float64{}, fmt.Errorf("art: polygon points %q", a["points"])
	}
	var pts []point
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i < len(fields); i += 2 {
		x, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return nil, box, err
		}
		y, err := strconv.ParseFloat(fields[i+1], 64)
		if err != nil {
			return nil, box, err
		}
		pts = append(pts, r.device(m, x, y))
		box = [4]float64{math.Min(box[0], x), math.Min(box[1], y), math.Max(box[2], x), math.Max(box[3], y)}
	}
	return [][]point{pts}, box, nil
}

// stroke turns polylines into the shapes a round-capped stroke of width w covers:
// a quad for each segment and a disc at each end and joint.
func (r *raster) stroke(lines [][]point, w float64) [][]point {
	var out [][]point
	half := w / 2
	disc := func(p point) {
		steps := max(12, int(half*math.Pi))
		pts := make([]point, steps)
		for i := range pts {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(steps))
			pts[i] = point{p.x + half*c, p.y + half*s}
		}
		out = append(out, pts)
	}
	for _, line := range lines {
		for i, p := range line {
			disc(p)
			if i == 0 {
				continue
			}
			q := line[i-1]
			dx, dy := p.x-q.x, p.y-q.y
			l := math.Hypot(dx, dy)
			if l == 0 {
				continue
			}
			nx, ny := -dy/l*half, dx/l*half
			out = append(out, []point{{q.x + nx, q.y + ny}, {p.x + nx, p.y + ny}, {p.x - nx, p.y - ny}, {q.x - nx, q.y - ny}})
		}
	}
	return out
}

var (
	fontOnce sync.Once
	fontFace *opentype.Font
	fontErr  error
)

// text draws the letters of the initials: centred on x, on the middle line at y.
func (r *raster) text(a map[string]string, s string) error {
	fontOnce.Do(func() { fontFace, fontErr = opentype.Parse(gobold.TTF) })
	if fontErr != nil {
		return fontErr
	}
	v, err := nums(a, "x", "y", "font-size")
	if err != nil {
		return err
	}
	ink, err := parseColour(a["fill"])
	if err != nil {
		return err
	}
	face, err := opentype.NewFace(fontFace, &opentype.FaceOptions{Size: v[2] * r.scale, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return err
	}
	defer face.Close()
	d := font.Drawer{Dst: r.img, Src: &image.Uniform{C: ink}, Face: face}
	metrics := face.Metrics()
	// A line's middle is halfway between its top and its bottom, and the
	// capitals the initials are written in sit above the baseline, so the
	// middle of the letters is half of the cap height over it.
	capHeight := float64(metrics.CapHeight) / 64
	if capHeight == 0 {
		capHeight = float64(metrics.Ascent) / 64 * 0.72
	}
	width := float64(d.MeasureString(s)) / 64
	d.Dot = fixed.Point26_6{
		X: fixed.Int26_6(math.Round((v[0]*r.scale - width/2) * 64)),
		Y: fixed.Int26_6(math.Round((v[1]*r.scale + capHeight/2) * 64)),
	}
	d.DrawString(s)
	return nil
}
