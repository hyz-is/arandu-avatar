package unit_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"

	photofit "github.com/hyz-is/arandu-avatar/photo"
)

var photoSides = []int{48, 96, 160}

var photoLimits = photofit.Limits{MaxPixels: 4_000_000, JPEGQuality: 85}

func TestAPhotoKeepsItsProportionsAtEverySide(t *testing.T) {
	t.Parallel()

	fitted, err := photofit.Fit(encodeJPEG(t, photo(400, 300)), photoSides, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	if fitted.Type != "image/jpeg" || fitted.Extension != ".jpg" {
		t.Fatalf("type = %s %s", fitted.Type, fitted.Extension)
	}
	want := [][2]int{{48, 36}, {96, 72}, {160, 120}}
	if len(fitted.Frames) != len(want) {
		t.Fatalf("%d frames, want %d", len(fitted.Frames), len(want))
	}
	for i, f := range fitted.Frames {
		if f.Width != want[i][0] || f.Height != want[i][1] {
			t.Errorf("frame %d is said to be %dx%d, want %v", i, f.Width, f.Height, want[i])
		}
		if b := decode(t, f.Body).Bounds(); b.Dx() != f.Width || b.Dy() != f.Height {
			t.Errorf("frame %d decodes as %dx%d, said %dx%d", i, b.Dx(), b.Dy(), f.Width, f.Height)
		}
	}
	if l := fitted.Largest(); l.Width != 160 {
		t.Errorf("Largest is %dx%d", l.Width, l.Height)
	}
}

func TestAPortraitPhotoFitsItsHeight(t *testing.T) {
	t.Parallel()

	fitted, err := photofit.Fit(encodeJPEG(t, photo(300, 400)), []int{160}, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	if f := fitted.Frames[0]; f.Width != 120 || f.Height != 160 {
		t.Errorf("frame is %dx%d, want 120x160", f.Width, f.Height)
	}
}

func TestASmallPhotoIsNeverBlownUpNorStoredTwice(t *testing.T) {
	t.Parallel()

	fitted, err := photofit.Fit(encodeJPEG(t, photo(120, 90)), photoSides, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	// 48 fits, 96 fits, 160 is above the photo: it is the photo at 120x90, once.
	want := [][2]int{{48, 36}, {96, 72}, {120, 90}}
	if len(fitted.Frames) != len(want) {
		t.Fatalf("%d frames, want %d", len(fitted.Frames), len(want))
	}
	for i, f := range fitted.Frames {
		if f.Width != want[i][0] || f.Height != want[i][1] {
			t.Errorf("frame %d is %dx%d, want %v", i, f.Width, f.Height, want[i])
		}
	}
}

func TestEXIFAndGPSAreGoneFromEveryFrameOfAPhoto(t *testing.T) {
	t.Parallel()

	source := withEXIF(t, encodeJPEG(t, photo(320, 200)), 1)
	if !bytes.Contains(source, []byte("GPSLatitude")) {
		t.Fatal("the fixture carries no GPS")
	}
	fitted, err := photofit.Fit(source, photoSides, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fitted.Frames {
		for _, marker := range []string{"Exif", "GPSLatitude", "GPSLongitude", "SECRET-CAMERA-SERIAL", "\xFF\xE1"} {
			if bytes.Contains(f.Body, []byte(marker)) {
				t.Errorf("frame %dx%d still carries %q", f.Width, f.Height, marker)
			}
		}
	}
}

func TestTheEXIFOrientationTurnsAPhotoUpright(t *testing.T) {
	t.Parallel()

	// Stored 200x100, red left and blue right, with orientation 6: upright it
	// is 100x200 with red on top.
	fitted, err := photofit.Fit(withEXIF(t, encodeJPEG(t, photo(200, 100)), 6), []int{80}, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	f := fitted.Frames[0]
	if f.Width != 40 || f.Height != 80 {
		t.Fatalf("frame is %dx%d, want 40x80", f.Width, f.Height)
	}
	img := decode(t, f.Body)
	tr, _, tb, _ := img.At(20, 6).RGBA()
	br, _, bb, _ := img.At(20, 74).RGBA()
	if !(tr > tb && bb > br) {
		t.Errorf("orientation 6 did not put red on top and blue below")
	}
}

func TestATransparentPhotoStaysPNG(t *testing.T) {
	t.Parallel()

	img := image.NewNRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, color.NRGBA{R: 200, A: uint8(x * 2)})
		}
	}
	fitted, err := photofit.Fit(encodePNG(t, img), []int{50}, photoLimits)
	if err != nil {
		t.Fatal(err)
	}
	if fitted.Type != "image/png" || fitted.Extension != ".png" {
		t.Errorf("type = %s %s, want image/png", fitted.Type, fitted.Extension)
	}
}

func TestAPhotoIsRefusedForWhatItIsNotForItsName(t *testing.T) {
	t.Parallel()

	if _, err := photofit.Fit([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), photoSides, photoLimits); !errors.Is(err, photofit.ErrType) {
		t.Errorf("an SVG: err = %v, want ErrType", err)
	}
	if _, err := photofit.Fit(bombPNG(50000, 50000), photoSides, photoLimits); !errors.Is(err, photofit.ErrTooLarge) {
		t.Errorf("a pixel bomb: err = %v, want ErrTooLarge", err)
	}
	if _, err := photofit.Fit([]byte("\xFF\xD8\xFFgarbage"), photoSides, photoLimits); !errors.Is(err, photofit.ErrCorrupt) {
		t.Errorf("a broken JPEG: err = %v, want ErrCorrupt", err)
	}
}

func TestBoundsIsWhatFitMakes(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ w, h, side, ww, wh int }{
		{4000, 3000, 1600, 1600, 1200},
		{3000, 4000, 1600, 1200, 1600},
		{1000, 1000, 1600, 1000, 1000},
		{1601, 1, 1600, 1600, 1},
		{0, 10, 1600, 0, 0},
	} {
		if w, h := photofit.Bounds(c.w, c.h, c.side); w != c.ww || h != c.wh {
			t.Errorf("Bounds(%d, %d, %d) = %dx%d, want %dx%d", c.w, c.h, c.side, w, h, c.ww, c.wh)
		}
	}
}
