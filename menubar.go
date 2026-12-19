package main

import (
	"bytes"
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
	menuWidth   = 184
	menuHeight  = 19
	menuScale   = 2
	menuLeading = 20
)

type menuLyrics struct {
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

func renderStrip(text string) *image.RGBA {
	layout := ui.ShapeText(text, s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.MaxLines(1)), 4096)
	width := max(menuWidth, int(math.Ceil(float64(layout.Width)))+menuLeading+2)
	return ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent)).Draw(func(p *ui.Painter, r ui.Rect) {
			black := s.Hex("#000000")
			waveform(p, ui.Rect{X: 1, Y: 3, W: 14, H: 13}, black)
			p.Text(layout, (r.W+menuLeading-layout.Width)/2, (r.H-layout.Height)/2, black)
		})
	}, width, menuHeight, menuScale)
}

func (m *menuLyrics) viewport(left int) *image.RGBA {
	const start, end, fade = menuLeading * menuScale, menuWidth * menuScale, 8 * menuScale
	if m.visible == nil {
		m.visible = image.NewRGBA(image.Rect(0, 0, end, menuHeight*menuScale))
	}
	dst := m.visible
	draw.Draw(dst, image.Rect(0, 0, start, dst.Rect.Dy()), m.strip, image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(start, 0, end, dst.Rect.Dy()), m.strip, image.Pt(start+left, 0), draw.Src)
	for y := range dst.Rect.Dy() {
		for x := range fade {
			if left > 0 {
				i := dst.PixOffset(start+x, y) + 3
				dst.Pix[i] = uint8(int(dst.Pix[i]) * x / fade)
			}
			if left+end < m.strip.Rect.Dx() {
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

func (m *menuLyrics) update(tray *mygo.Tray, d frame, enabled bool) time.Duration {
	text := d.line.Text
	if text == "" && d.title != "" {
		text = d.title
	}
	if !enabled || text == "" {
		if m.strip != nil {
			_ = tray.SetIconSize(nil, true, menuWidth, menuHeight)
			m.strip, m.text = nil, ""
		}
		tray.SetTitle("♫")
		tip := name
		if d.status != "" {
			tip = d.status
		}
		tray.SetToolTip(tip)
		tray.SetAccessibilityLabel(name)
		return 0
	}
	if m.text != text {
		m.text, m.strip, m.left = text, renderStrip(text), -1
		tray.SetTitle("")
		tray.SetToolTip(text)
		tray.SetAccessibilityLabel(name + " · " + text)
	}
	width := menuWidth * menuScale
	var left int
	var wait time.Duration
	if d.line.Text != "" {
		left, wait = scrollPosition(m.strip.Bounds().Dx()-width, d.elapsed, d.length)
	}
	if !d.playing {
		wait = 0
	}
	if m.left != left {
		crop := m.viewport(left)
		m.buffer.Reset()
		encoder := png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: &m.pool}
		if err := encoder.Encode(&m.buffer, crop); err != nil {
			log.Print(err)
		} else if err := tray.SetIconSize(m.buffer.Bytes(), true, menuWidth, menuHeight); err != nil {
			log.Print(err)
		} else {
			m.left = left
		}
	}
	return wait
}
