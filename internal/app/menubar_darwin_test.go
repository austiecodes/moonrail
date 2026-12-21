package app

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

func TestNativeMenuImage(t *testing.T) {
	mygo.RunOnMain(func() {
		if menuAPI() == nil {
			t.Error("cannot load menu graphics")
			return
		}
		pool := send(class("NSAutoreleasePool"), "new")
		defer send(pool, "drain")
		cell := send(class("NSImageCell"), "new")
		defer send(cell, "release")
		m := menuLyrics{width: defaultMenuWidth, button: statusButton(cell)}
		for _, text := range []string{"", "Sunrise", "月台上的星光", "Café 🎵", "The river bends beneath the tracks"} {
			width := menuHeight
			if text != "" {
				width = defaultMenuWidth + menuLeading
				m.strip = drawMenuText(text, m.strip, defaultMenuWidth)
				if m.strip == nil || m.strip.Rect.Dy() != menuHeight*menuScale {
					t.Errorf("no bitmap for %q", text)
					continue
				}
				var ink, clear bool
				for i := 3; i < len(m.strip.Pix); i += 4 {
					ink = ink || m.strip.Pix[i] > 150
					clear = clear || m.strip.Pix[i] == 0
				}
				if !ink || !clear {
					t.Errorf("empty or opaque template for %q", text)
				}
			}
			if !m.button.setImage(m.viewport(0)) {
				t.Errorf("cannot set the image for %q", text)
				continue
			}
			img := send(cell, "image")
			size := objc.Send[imageSize](img, objc.RegisterName("size"))
			if !objc.Send[bool](img, objc.RegisterName("isTemplate")) || size.width != float64(width) || size.height != menuHeight {
				t.Errorf("incorrect template for %q, size %+v", text, size)
			}
		}
	})
}

func TestMenuStripReuse(t *testing.T) {
	mygo.RunOnMain(func() {
		first := renderStrip("The river bends beneath the tracks", nil, defaultMenuWidth)
		small := renderStrip("Sunrise", first, defaultMenuWidth)
		fresh := renderStrip("Sunrise", nil, defaultMenuWidth)
		if first != small || small.Rect != fresh.Rect || small.Stride != fresh.Stride || !bytes.Equal(small.Pix, fresh.Pix) {
			t.Error("reused bitmap differs from a fresh one")
		}
		large := renderStrip(strings.Repeat("Night train ", 30), small, defaultMenuWidth)
		short := renderStrip("Moon", large, defaultMenuWidth)
		if cap(short.Pix) > 2*len(short.Pix) {
			t.Error("a short line kept an oversized bitmap")
		}
	})
}

func BenchmarkRenderStrip(b *testing.B) {
	mygo.RunOnMain(func() {
		var strip *image.RGBA
		for b.Loop() {
			strip = renderStrip("Each window holds a little moon", strip, defaultMenuWidth)
		}
	})
}

func BenchmarkMenuScroll(b *testing.B) {
	mygo.RunOnMain(func() {
		pool := send(class("NSAutoreleasePool"), "new")
		defer send(pool, "drain")
		cell := send(class("NSImageCell"), "new")
		defer send(cell, "release")
		m := menuLyrics{width: defaultMenuWidth, button: statusButton(cell)}
		m.strip = renderStrip("The river bends beneath the tracks, and morning finds us on the coast", nil, defaultMenuWidth)
		overflow := m.strip.Rect.Dx() - defaultMenuWidth*menuScale
		left := 0.0
		for b.Loop() {
			if !m.button.setImage(m.viewport(left)) {
				b.Error("cannot update the menu image")
				return
			}
			left = math.Mod(left+0.5, float64(overflow)+1)
		}
		b.ReportMetric(float64(cap(m.strip.Pix)), "bytes/strip")
	})
}
