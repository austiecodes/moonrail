package app

import (
	"bytes"
	"cmp"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	menuWidth     = 184
	menuHeight    = 19
	menuScale     = 2
	menuLeading   = menuHeight + 4
	menuTextWidth = menuWidth - menuLeading
)

var menuLogo = logoTemplate.Image(menuHeight*menuScale, menuHeight*menuScale, nil)

type menuLyrics struct {
	button  statusButton
	text    string
	strip   *image.RGBA
	visible *image.RGBA
	left    int
	buffer  bytes.Buffer
	pool    pngBuffer
}

type pngBuffer struct{ buf *png.EncoderBuffer }

func (p *pngBuffer) Get() *png.EncoderBuffer    { return p.buf }
func (p *pngBuffer) Put(buf *png.EncoderBuffer) { p.buf = buf }

func renderStrip(text string, dst *image.RGBA) *image.RGBA {
	if text == "" {
		return nil
	}
	if img := drawMenuText(text, dst); img != nil {
		return img
	}
	layout := ui.ShapeText(text, s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.MaxLines(1)), 4096)
	width := max(menuTextWidth, int(math.Ceil(float64(layout.Width)))+2)
	return ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Text(layout, (r.W-layout.Width)/2, (r.H-layout.Height)/2, s.Palette.Text)
		})
	}, width, menuHeight, menuScale)
}

func (m *menuLyrics) viewport(left int) *image.RGBA {
	if m.strip == nil {
		return menuLogo
	}
	const start, end, fade = menuLeading * menuScale, menuWidth * menuScale, 8 * menuScale
	if m.visible == nil {
		m.visible = image.NewRGBA(image.Rect(0, 0, end, menuHeight*menuScale))
		draw.Draw(m.visible, menuLogo.Bounds(), menuLogo, image.Point{}, draw.Src)
	}
	dst := m.visible
	draw.Draw(dst, image.Rect(start, 0, end, dst.Rect.Dy()), m.strip, image.Pt(left, 0), draw.Src)
	fadeRight := left+menuTextWidth*menuScale < m.strip.Rect.Dx()
	if left == 0 && !fadeRight {
		return dst
	}
	for y := range dst.Rect.Dy() {
		for x := range fade {
			if left > 0 {
				i := dst.PixOffset(start+x, y) + 3
				dst.Pix[i] = uint8(int(dst.Pix[i]) * x / fade)
			}
			if fadeRight {
				i := dst.PixOffset(end-1-x, y) + 3
				dst.Pix[i] = uint8(int(dst.Pix[i]) * x / fade)
			}
		}
	}
	return dst
}

func scrollPosition(overflow int, elapsed, length time.Duration) (int, time.Duration) {
	if overflow <= 0 {
		return 0, 0
	}
	if length <= 0 {
		length = 6 * time.Second
	}
	hold := min(length/5, 700*time.Millisecond)
	if elapsed < hold {
		return 0, hold - elapsed
	}
	if elapsed >= length-hold {
		return overflow, 0
	}
	fraction := float64(elapsed-hold) / float64(length-2*hold)
	return int(math.Round(float64(overflow) * fraction)), max(time.Second/20, (length-2*hold)/time.Duration(overflow))
}

func (m *menuLyrics) setIcon(tray *mygo.Tray, img *image.RGBA) error {
	if m.button != 0 {
		if m.button.setImage(img) {
			return nil
		}
		m.button = 0
	}
	m.buffer.Reset()
	encoder := png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: &m.pool}
	if err := encoder.Encode(&m.buffer, img); err != nil {
		return err
	}
	return tray.SetIconSize(m.buffer.Bytes(), true, img.Rect.Dx()/menuScale, menuHeight)
}

func (m *menuLyrics) update(tray *mygo.Tray, d frame, enabled bool) time.Duration {
	var text string
	if enabled {
		text = cmp.Or(d.line.Text, d.title)
	}
	if text == "" {
		tray.SetToolTip(cmp.Or(d.status, name))
		tray.SetAccessibilityLabel(name)
	} else if text != m.text {
		tray.SetToolTip(text)
		tray.SetAccessibilityLabel(name + " · " + text)
	}
	if text != m.text {
		m.text, m.strip, m.left = text, renderStrip(text, m.strip), -1
	}
	var left int
	var wait time.Duration
	if m.strip != nil && d.line.Text != "" {
		overflow := m.strip.Rect.Dx() - menuTextWidth*menuScale
		left, wait = scrollPosition(overflow, d.elapsed, d.length)
		if !d.playing {
			wait = 0
		}
	}
	if left == m.left {
		return wait
	}
	if err := m.setIcon(tray, m.viewport(left)); err != nil {
		log.Print(err)
		return wait
	}
	m.left = left
	return wait
}
