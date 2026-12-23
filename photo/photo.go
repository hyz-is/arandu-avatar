// Package photo turns an uploaded photo -- a shop front, a dish, a room, any
// picture that is not somebody's face in a square -- into the few sizes a page
// serves it at, with nothing in them but pixels.
//
// It is the avatar's own pipeline without the square: the bytes are recognised
// by what they are (JPEG, PNG or WebP), the size the header declares is held
// against a ceiling before a pixel is decoded, the picture is turned the way
// its EXIF orientation says is up, and it is encoded again at each size, which
// removes every byte of metadata -- EXIF, the GPS position of the phone that
// took it, thumbnails, comments, the camera's serial number. A photo somebody
// took at home and sent as their business's says nothing about where the home
// is.
//
// It holds no state, opens no file and makes no request: the application keeps
// the frames on its own disk, under keys its server generates.
//
//	fitted, err := photo.Fit(body, []int{480, 960, 1600}, photo.Limits{MaxPixels: 40_000_000})
//	for _, f := range fitted.Frames { ... f.Width, f.Height, f.Body ... }
//
// It is pure Go, as the rest of the package: nothing here links C.
package photo

import "github.com/hyz-is/arandu-avatar/internal/imaging"

// What a refused upload is refused for. They are the avatar's own errors, so a
// caller that tells them apart for one tells them apart for both.
var (
	// ErrType is bytes that are not a JPEG, a PNG or a WebP.
	ErrType = imaging.ErrType
	// ErrCorrupt is a file that starts like a picture and cannot be read as one.
	ErrCorrupt = imaging.ErrCorrupt
	// ErrTooLarge is a picture that declares more pixels than Limits.MaxPixels.
	ErrTooLarge = imaging.ErrTooLarge
)

// Limits are what Fit holds a picture to.
type Limits struct {
	// MaxPixels is the most pixels a picture may declare, width times height.
	// Zero is no ceiling, which an application on the internet never wants.
	MaxPixels int
	// JPEGQuality is the quality JPEG frames are encoded at, 1 to 100; zero is
	// 85.
	JPEGQuality int
}

// Frame is the photo at one size.
type Frame struct {
	// Width and Height are its size in pixels, upright.
	Width, Height int
	// Body is the encoded picture.
	Body []byte
}

// Fitted is what an upload became.
type Fitted struct {
	// Type is the content type of every frame: image/jpeg, or image/png when
	// the photo has transparency worth keeping.
	Type string
	// Extension is the file extension that goes with Type, with its dot.
	Extension string
	// Frames are the photo at each size, ascending. There is always one.
	Frames []Frame
}

// Largest is the biggest frame.
func (f Fitted) Largest() Frame { return f.Frames[len(f.Frames)-1] }

// Fit checks, decodes, orients and encodes an upload again, once for every
// side in sides: the longer side of the frame, its proportions kept. sides are
// ascending. A side larger than the photo gives the photo at its own size, once,
// so a small photo is never blown up and never stored twice.
func Fit(src []byte, sides []int, limits Limits) (Fitted, error) {
	res, err := imaging.Fit(src, sides, imaging.Limits{MaxPixels: limits.MaxPixels, JPEGQuality: limits.JPEGQuality})
	if err != nil {
		return Fitted{}, err
	}
	out := Fitted{Type: res.Type, Extension: res.Extension, Frames: make([]Frame, len(res.Frames))}
	for i, f := range res.Frames {
		out.Frames[i] = Frame{Width: f.Width, Height: f.Height, Body: f.Body}
	}
	return out, nil
}

// Bounds is the size a photo width by height is given when its longer side is
// fitted into side: what Fit makes of it, without decoding anything. A page
// that knows the size of the largest frame computes the others with it, for
// the width and height of an <img> and the descriptors of its srcset.
func Bounds(width, height, side int) (int, int) { return imaging.Bounds(width, height, side) }
