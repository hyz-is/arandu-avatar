package imaging

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
)

// Frame is a picture fitted inside one side, its proportions kept.
type Frame struct {
	// Width and Height are the frame's size in pixels, upright.
	Width, Height int
	// Body is the encoded picture.
	Body []byte
}

// Fitted is what Fit made of an upload.
type Fitted struct {
	// Type is the content type of every frame: image/jpeg, or image/png when
	// the picture has transparency worth keeping.
	Type string
	// Extension is the file extension that goes with Type, with its dot.
	Extension string
	// Frames are the picture at each side asked for that is not larger than
	// the picture itself, ascending, and the picture at its own size in place
	// of every side above it. There is always at least one.
	Frames []Frame
}

// Bounds is the size of a picture width by height once its longer side is
// fitted into side, its proportions kept and no side under one pixel. A picture
// whose longer side is already within side keeps its size: nothing is made
// larger than it came.
func Bounds(width, height, side int) (int, int) {
	if width < 1 || height < 1 || side < 1 {
		return 0, 0
	}
	long := max(width, height)
	if long <= side {
		return width, height
	}
	scale := func(n int) int { return max(1, (n*side+long/2)/long) }
	if width >= height {
		return side, scale(height)
	}
	return scale(width), side
}

// Fit checks, decodes and orients an upload, then encodes it again at every
// side in sides -- the longer side of each frame, ascending -- with its
// proportions kept. Like Process, it writes nothing back but pixels, so EXIF,
// GPS, thumbnails and comments are gone from every frame.
//
// The picture is scaled while it is still stored the way the camera wrote it,
// where the scaler has its fast path for a decoded JPEG, and only the scaled
// copy is turned upright, so a phone's portrait photo costs a fraction of a
// generic pixel walk.
func Fit(src []byte, sides []int, limits Limits) (Fitted, error) {
	if len(sides) == 0 {
		return Fitted{}, fmt.Errorf("imaging: no side to fit the picture in")
	}
	kind, ok := Detect(src)
	if !ok {
		return Fitted{}, ErrType
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return Fitted{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return Fitted{}, ErrCorrupt
	}
	if limits.MaxPixels > 0 && int64(cfg.Width)*int64(cfg.Height) > int64(limits.MaxPixels) {
		return Fitted{}, ErrTooLarge
	}
	decoded, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return Fitted{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}

	orientation := 1
	if kind == JPEG {
		orientation = exifOrientation(src)
	}
	stored := decoded.Bounds()
	turned := orientation >= 5 && orientation <= 8
	uw, uh := stored.Dx(), stored.Dy()
	if turned {
		uw, uh = uh, uw
	}

	// The frames, upright, without repeating the picture's own size when
	// several sides are above it.
	var plan [][2]int
	for _, side := range sides {
		w, h := Bounds(uw, uh, side)
		if w == 0 {
			continue
		}
		if n := len(plan); n > 0 && plan[n-1] == [2]int{w, h} {
			continue
		}
		plan = append(plan, [2]int{w, h})
	}
	if len(plan) == 0 {
		return Fitted{}, ErrTooSmall
	}

	largest := plan[len(plan)-1]
	sw, sh := largest[0], largest[1]
	if turned {
		sw, sh = sh, sw
	}
	scaled := image.NewRGBA(image.Rect(0, 0, sw, sh))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), decoded, stored, xdraw.Src, nil)
	base := upright(scaled, orientation)

	transparent := seeThrough(base)
	out := Fitted{Type: "image/jpeg", Extension: ".jpg"}
	if transparent {
		out.Type, out.Extension = "image/png", ".png"
	}
	for _, size := range plan {
		frame := base
		if size != largest {
			frame = image.NewRGBA(image.Rect(0, 0, size[0], size[1]))
			xdraw.CatmullRom.Scale(frame, frame.Bounds(), base, base.Bounds(), xdraw.Src, nil)
		}
		body, err := encodeFrame(frame, transparent, limits.JPEGQuality)
		if err != nil {
			return Fitted{}, err
		}
		out.Frames = append(out.Frames, Frame{Width: size[0], Height: size[1], Body: body})
	}
	return out, nil
}

// upright copies a picture into the way its EXIF orientation says is up.
func upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	view := orientedImage{src: src, orientation: orientation, w: b.Dx(), h: b.Dy()}
	out := view.Bounds()
	dst := image.NewRGBA(out)
	for y := 0; y < out.Dy(); y++ {
		for x := 0; x < out.Dx(); x++ {
			sx, sy := view.source(x, y)
			from := sy*src.Stride + sx*4
			to := y*dst.Stride + x*4
			copy(dst.Pix[to:to+4], src.Pix[from:from+4])
		}
	}
	return dst
}

// source is the point of the stored picture that the upright point (x, y)
// shows, counted from the stored picture's top-left corner.
func (o orientedImage) source(x, y int) (int, int) {
	switch o.orientation {
	case 2: // mirrored horizontally
		return o.w - 1 - x, y
	case 3: // rotated 180
		return o.w - 1 - x, o.h - 1 - y
	case 4: // mirrored vertically
		return x, o.h - 1 - y
	case 5: // transposed
		return y, x
	case 6: // rotated 90 clockwise
		return y, o.h - 1 - x
	case 7: // transversed
		return o.w - 1 - y, o.h - 1 - x
	case 8: // rotated 90 counter-clockwise
		return o.w - 1 - y, x
	}
	return x, y
}

// seeThrough reports whether any pixel is visibly see-through, with the same
// threshold hasTransparency uses.
func seeThrough(img *image.RGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 0xF0 {
			return true
		}
	}
	return false
}

func encodeFrame(img *image.RGBA, transparent bool, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if transparent {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, img); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	if quality < 1 || quality > 100 {
		quality = 85
	}
	// Opaque: the alpha is dropped by setting it full, which is what the JPEG
	// encoder would read anyway, without a second copy of the picture.
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 0xFF
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
