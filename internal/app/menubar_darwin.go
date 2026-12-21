package app

import (
	"image"
	"math"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type statusButton objc.ID

type imageSize struct {
	_             structs.HostLayout
	width, height float64
}

type menuGraphics struct {
	poolClass, imageClass               objc.ID
	newPool, drain, alloc, releaseImage objc.SEL
	fromCGImage, setTemplate, setImage  objc.SEL

	fontKey  objc.ID
	line     func(objc.ID) uintptr
	measure  func(uintptr, *float64, *float64, *float64) float64
	draw     func(uintptr, uintptr)
	release  func(uintptr)
	rgb      func() uintptr
	bitmap   func(uintptr, int, int, int, int, uintptr, uint32) uintptr
	pixels   func(uintptr) *byte
	snapshot func(uintptr) uintptr
	scale    func(uintptr, float64, float64)
	position func(uintptr, float64, float64)
	objcSend func(objc.ID, objc.SEL, uintptr, imageSize) objc.ID
}

func appKitValue(symbol string) objc.ID {
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, symbol)
	if err != nil {
		return 0
	}
	return **(**objc.ID)(unsafe.Pointer(&addr))
}

var menuAPI = sync.OnceValue(func() *menuGraphics {
	for _, name := range []string{"AppKit", "CoreText", "CoreGraphics"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return nil
		}
	}
	g := &menuGraphics{
		poolClass:    class("NSAutoreleasePool"),
		imageClass:   class("NSImage"),
		newPool:      objc.RegisterName("new"),
		drain:        objc.RegisterName("drain"),
		alloc:        objc.RegisterName("alloc"),
		releaseImage: objc.RegisterName("release"),
		fromCGImage:  objc.RegisterName("initWithCGImage:size:"),
		setTemplate:  objc.RegisterName("setTemplate:"),
		setImage:     objc.RegisterName("setImage:"),
		fontKey:      appKitValue("NSFontAttributeName"),
	}
	if g.fontKey == 0 {
		return nil
	}
	bind := func(fn any, name string) { purego.RegisterLibFunc(fn, purego.RTLD_DEFAULT, name) }
	bind(&g.line, "CTLineCreateWithAttributedString")
	bind(&g.measure, "CTLineGetTypographicBounds")
	bind(&g.draw, "CTLineDraw")
	bind(&g.release, "CFRelease")
	bind(&g.rgb, "CGColorSpaceCreateDeviceRGB")
	bind(&g.bitmap, "CGBitmapContextCreate")
	bind(&g.pixels, "CGBitmapContextGetData")
	bind(&g.snapshot, "CGBitmapContextCreateImage")
	bind(&g.scale, "CGContextScaleCTM")
	bind(&g.position, "CGContextSetTextPosition")
	bind(&g.objcSend, "objc_msgSend")
	return g
})

func send(obj objc.ID, selector string, args ...any) objc.ID {
	return obj.Send(objc.RegisterName(selector), args...)
}

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func findStatusButton() statusButton {
	g := menuAPI()
	if g == nil {
		return 0
	}
	app := appKitValue("NSApp")
	if app == 0 {
		return 0
	}
	pool := g.poolClass.Send(g.newPool)
	defer pool.Send(g.drain)
	kind := objc.GetClass("NSStatusBarButton")
	tip := send(class("NSString"), "stringWithUTF8String:", name)
	var find func(objc.ID) objc.ID
	find = func(view objc.ID) objc.ID {
		if objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), kind) &&
			objc.Send[bool](send(view, "toolTip"), objc.RegisterName("isEqualToString:"), tip) {
			return view
		}
		children := send(view, "subviews")
		for i := range int(send(children, "count")) {
			if button := find(send(children, "objectAtIndex:", i)); button != 0 {
				return button
			}
		}
		return 0
	}
	windows := send(app, "windows")
	for i := range int(send(windows, "count")) {
		window := send(windows, "objectAtIndex:", i)
		if button := find(send(window, "contentView")); button != 0 {
			return statusButton(button)
		}
	}
	return 0
}

func (g *menuGraphics) canvas(w, h int) (uintptr, []byte) {
	const premultipliedLast = 1
	const byteOrder32Big = 4 << 12
	space := g.rgb()
	if space == 0 {
		return 0, nil
	}
	defer g.release(space)
	ctx := g.bitmap(0, w, h, 8, w*4, space, premultipliedLast|byteOrder32Big)
	if ctx == 0 {
		return 0, nil
	}
	return ctx, unsafe.Slice(g.pixels(ctx), w*h*4)
}

func drawMenuText(text string, dst *image.RGBA, minWidth int) *image.RGBA {
	g := menuAPI()
	if g == nil {
		return nil
	}
	pool := g.poolClass.Send(g.newPool)
	defer pool.Send(g.drain)
	const medium = 0.23
	font := send(class("NSFont"), "systemFontOfSize:weight:", 14.0, medium)
	attrs := send(class("NSDictionary"), "dictionaryWithObject:forKey:", font, g.fontKey)
	const utf8Encoding = 4
	str := send(send(class("NSString"), "alloc"), "initWithBytes:length:encoding:", unsafe.StringData(text), len(text), utf8Encoding)
	if str == 0 {
		return nil
	}
	defer send(str, "release")
	styled := send(send(class("NSAttributedString"), "alloc"), "initWithString:attributes:", str, attrs)
	defer send(styled, "release")
	line := g.line(styled)
	if line == 0 {
		return nil
	}
	defer g.release(line)
	var ascent, descent float64
	length := g.measure(line, &ascent, &descent, nil)
	width := max(minWidth, int(math.Ceil(length))+2)
	if width > maxMenuStripWidth {
		return nil
	}
	w, h := width*menuScale, menuHeight*menuScale
	ctx, pixels := g.canvas(w, h)
	if ctx == 0 {
		return nil
	}
	defer g.release(ctx)
	g.scale(ctx, menuScale, menuScale)
	g.position(ctx, (float64(width)-length)/2, (menuHeight-ascent+descent)/2)
	g.draw(line, ctx)
	if dst == nil || cap(dst.Pix) < len(pixels) || cap(dst.Pix) > 2*len(pixels) {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	} else {
		dst.Rect = image.Rect(0, 0, w, h)
		dst.Stride = w * 4
		dst.Pix = dst.Pix[:len(pixels)]
	}
	copy(dst.Pix, pixels)
	return dst
}

func (button statusButton) setImage(img *image.RGBA) bool {
	g := menuAPI()
	pool := g.poolClass.Send(g.newPool)
	defer pool.Send(g.drain)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ctx, pixels := g.canvas(w, h)
	if ctx == 0 {
		return false
	}
	defer g.release(ctx)
	copy(pixels, img.Pix)
	snapshot := g.snapshot(ctx)
	if snapshot == 0 {
		return false
	}
	defer g.release(snapshot)
	size := imageSize{width: float64(w) / menuScale, height: float64(h) / menuScale}
	ns := g.objcSend(g.imageClass.Send(g.alloc), g.fromCGImage, snapshot, size)
	if ns == 0 {
		return false
	}
	defer ns.Send(g.releaseImage)
	ns.Send(g.setTemplate, true)
	objc.ID(button).Send(g.setImage, ns)
	return true
}
