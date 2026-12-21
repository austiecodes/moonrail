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
	minMenuWidth      = 100
	maxMenuWidth      = 300
	defaultMenuWidth  = 220
	menuHeight        = 19
	menuScale         = 2
	menuLeading       = menuHeight + 4
	menuScrollFPS     = 60
	menuScrollFrame   = time.Second / menuScrollFPS
	menuFadeWidth     = 8
	maxMenuStripWidth = 4096
)

var menuLogo = logoTemplate.Image(menuHeight*menuScale, menuHeight*menuScale, nil)

type menuLyrics struct {
	button  statusButton
	text    string
	width   int
	strip   *image.RGBA
	visible *image.RGBA
	left    float64
	buffer  bytes.Buffer
	pool    pngBuffer
}

type pngBuffer struct{ buf *png.EncoderBuffer }

func (p *pngBuffer) Get() *png.EncoderBuffer    { return p.buf }
func (p *pngBuffer) Put(buf *png.EncoderBuffer) { p.buf = buf }

func renderStrip(text string, dst *image.RGBA, minWidth int) *image.RGBA {
	if text == "" {
		return nil
	}
	if img := drawMenuText(text, dst, minWidth); img != nil {
		return img
	}
	layout := ui.ShapeText(text, s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.MaxLines(1)), maxMenuStripWidth)
	width := max(minWidth, int(math.Ceil(float64(layout.Width)))+2)
	return ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Text(layout, (r.W-layout.Width)/2, (r.H-layout.Height)/2, s.Palette.Text)
		})
	}, width, menuHeight, menuScale)
}

func (m *menuLyrics) viewport(left float64) *image.RGBA {
	if m.strip == nil {
		return menuLogo
	}
	const start = menuLeading * menuScale
	end := start + m.width*menuScale
	fade := menuFadeWidth * menuScale
	if m.visible == nil || m.visible.Rect.Dx() != end {
		m.visible = image.NewRGBA(image.Rect(0, 0, end, menuHeight*menuScale))
		draw.Draw(m.visible, menuLogo.Bounds(), menuLogo, image.Point{}, draw.Src)
	}
	dst := m.visible
	if left == math.Trunc(left) {
		draw.Draw(dst, image.Rect(start, 0, end, dst.Rect.Dy()), m.strip, image.Pt(int(left), 0), draw.Src)
	} else {
		width := m.strip.Rect.Dx()
		for y := range dst.Rect.Dy() {
			for x := start; x < end; x++ {
				source := left + float64(x-start)
				i := int(source)
				fraction := source - float64(i)
				if i < 0 {
					i, fraction = 0, 0
				} else if i >= width-1 {
					i, fraction = width-1, 0
				}
				from := m.strip.PixOffset(i, y)
				to := from
				if fraction > 0 {
					to = m.strip.PixOffset(i+1, y)
				}
				destination := dst.PixOffset(x, y)
				for channel := range 4 {
					value := float64(m.strip.Pix[from+channel])
					if fraction > 0 {
						value += (float64(m.strip.Pix[to+channel]) - value) * fraction
					}
					dst.Pix[destination+channel] = uint8(value + 0.5)
				}
			}
		}
	}
	fadeRight := left+float64(m.width*menuScale) < float64(m.strip.Rect.Dx())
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

func scrollOffset(overflow int, elapsed, length time.Duration) (float64, time.Duration) {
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
		return float64(overflow), 0
	}
	moving := elapsed - hold
	duration := length - 2*hold
	fraction := float64(moving) / float64(duration)
	wait := duration - moving
	if wait > menuScrollFrame {
		wait = menuScrollFrame - moving%menuScrollFrame
	}
	return float64(overflow) * fraction, wait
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

func (m *menuLyrics) update(tray *mygo.Tray, d frame, enabled bool, width int) time.Duration {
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
	if text != m.text || width != m.width {
		m.width = width
		m.text, m.strip, m.left = text, renderStrip(text, m.strip, width), -1
	}
	var left float64
	var wait time.Duration
	if m.strip != nil && d.line.Text != "" {
		overflow := m.strip.Rect.Dx() - m.width*menuScale
		left, wait = scrollOffset(overflow, d.elapsed, d.length)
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
