package unit_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	avatar "github.com/hyz-is/arandu-avatar"
	"github.com/hyz-is/arandu-avatar/internal/art"
)

func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	return img
}

func TestEveryStyleDrawsAPNGOfTheSideAskedForAndTheSameOneEachTime(t *testing.T) {
	t.Parallel()

	for _, style := range art.Styles() {
		in := art.Input{Seed: "user:ada", Name: "Ada Lovelace"}
		first, err := art.RenderPNG(style, in, 128)
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		second, _ := art.RenderPNG(style, in, 128)
		if !bytes.Equal(first, second) {
			t.Errorf("%s: the same seed drew two different PNGs", style)
		}
		img := decode(t, first)
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Errorf("%s: %v, want 128 by 128", style, img.Bounds())
		}
		// Every style paints the whole square: no pixel is left transparent.
		for _, p := range []image.Point{{0, 0}, {127, 0}, {0, 127}, {127, 127}, {64, 64}} {
			if _, _, _, a := img.At(p.X, p.Y).RGBA(); a != 0xffff {
				t.Errorf("%s: the pixel at %v is not opaque", style, p)
			}
		}
	}
}

func TestAPNGHasTheColoursTheSVGWrites(t *testing.T) {
	t.Parallel()

	// A tile is flat colour, and its corner is the colour the SVG's first rect
	// writes; the letters are drawn in the ink on top of it.
	in := art.Input{Seed: "user:ada", Name: "Ada Lovelace"}
	svg := art.Render(art.Initials, in)
	tile := firstFill(t, svg, `<rect `)
	ink := firstFill(t, svg, `<text `)
	img := decode(t, mustPNG(t, art.Initials, in, 160))
	if got := toNRGBA(img.At(2, 2)); got != tile {
		t.Errorf("tile %v, want %v", got, tile)
	}
	var inked int
	for y := 0; y < 160; y++ {
		for x := 0; x < 160; x++ {
			if toNRGBA(img.At(x, y)) == ink {
				inked++
			}
		}
	}
	if inked < 200 {
		t.Errorf("the letters drew %d pixels of ink", inked)
	}

	// The silhouette's body covers the bottom middle in a second colour.
	sil := decode(t, mustPNG(t, art.Silhouette, in, 160))
	if toNRGBA(sil.At(80, 150)) == toNRGBA(sil.At(2, 2)) {
		t.Error("the silhouette has no body")
	}
	// The sunset is two gradients: its top and its bottom differ, and the middle
	// of a band is between its ends.
	sun := decode(t, mustPNG(t, art.Sunset, in, 160))
	if toNRGBA(sun.At(80, 1)) == toNRGBA(sun.At(80, 158)) {
		t.Error("the sunset is one colour")
	}
	if toNRGBA(sun.At(80, 1)) == toNRGBA(sun.At(80, 39)) {
		t.Error("the first band of the sunset is flat")
	}
}

func TestThePNGSideIsBounded(t *testing.T) {
	t.Parallel()

	for _, side := range []int{0, 15, 1025, -3} {
		if _, err := art.RenderPNG(art.Initials, art.Input{Seed: "x"}, side); err == nil {
			t.Errorf("side %d was drawn", side)
		}
	}
	p := avatar.Picture{Owner: avatar.Owner{Ref: avatar.User("1"), Name: "Ada Lovelace"}, Style: avatar.StyleBeam}
	if _, err := p.PNG(avatar.MaxPNGSide + 1); err != avatar.ErrPNGSide {
		t.Errorf("err = %v, want ErrPNGSide", err)
	}
	data, err := p.PNG(avatar.MinPNGSide)
	if err != nil || decode(t, data).Bounds().Dx() != avatar.MinPNGSide {
		t.Errorf("the smallest side: %v", err)
	}
}

func TestADrawingWithNoNameIsDrawnAsThePersonShape(t *testing.T) {
	t.Parallel()

	data, err := avatar.Picture{}.PNG(64)
	if err != nil {
		t.Fatal(err)
	}
	decode(t, data)
}

func mustPNG(t *testing.T, style art.Style, in art.Input, side int) []byte {
	t.Helper()
	data, err := art.RenderPNG(style, in, side)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func toNRGBA(c color.Color) color.NRGBA { return color.NRGBAModel.Convert(c).(color.NRGBA) }

// firstFill is the fill of the first element that starts with prefix, as a colour.
func firstFill(t *testing.T, svg, prefix string) color.NRGBA {
	t.Helper()
	_, rest, ok := bytes.Cut([]byte(svg), []byte(prefix))
	if !ok {
		t.Fatalf("no %s in %s", prefix, svg)
	}
	_, hex, ok := bytes.Cut(rest, []byte(`fill="#`))
	if !ok || len(hex) < 6 {
		t.Fatalf("no fill in %s", svg)
	}
	var r, g, b uint8
	for i, p := range []*uint8{&r, &g, &b} {
		var v uint8
		for _, ch := range hex[i*2 : i*2+2] {
			v <<= 4
			switch {
			case ch >= 'a':
				v |= uint8(ch-'a') + 10
			case ch >= 'A':
				v |= uint8(ch-'A') + 10
			default:
				v |= uint8(ch - '0')
			}
		}
		*p = v
	}
	return color.NRGBA{R: r, G: g, B: b, A: 0xff}
}
