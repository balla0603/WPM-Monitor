//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

const widgetW, widgetH = 224, 100

var widget uintptr
var widgetDPI = 96
var widgetDrag bool
var widgetGrab, widgetOrigin Point
var widgetReading SpeedReading
var widgetSignature string
var widgetFailed bool

type MonitorInfo struct {
	Size          uint32
	Monitor, Work Rect
	Flags         uint32
}

func widgetSize() (int, int) { return widgetW * widgetDPI / 96, widgetH * widgetDPI / 96 }
func widgetRegion(h uintptr) {
	w, hh := widgetSize()
	r := call(g, "CreateRoundRectRgn", 0, 0, i(w+1), i(hh+1), i(20*widgetDPI/96), i(20*widgetDPI/96))
	if r != 0 && call(u, "SetWindowRgn", h, r, 1) == 0 {
		call(g, "DeleteObject", r)
	}
}
func widgetPlacement(x, y int, useSaved bool) (int, int) {
	w, h := widgetSize()
	r := Rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	if !useSaved {
		r = Rect{0, 0, 1, 1}
	}
	mon := call(u, "MonitorFromRect", ptr(&r), 2)
	mi := MonitorInfo{Size: uint32(unsafe.Sizeof(MonitorInfo{}))}
	if mon != 0 && call(u, "GetMonitorInfoW", mon, ptr(&mi)) != 0 {
		if !useSaved {
			x = int(mi.Work.R) - w - 16*widgetDPI/96
			y = int(mi.Work.T) + 16*widgetDPI/96
		}
		x = max(int(mi.Work.L), min(x, max(int(mi.Work.L), int(mi.Work.R)-w)))
		y = max(int(mi.Work.T), min(y, max(int(mi.Work.T), int(mi.Work.B)-h)))
	}
	return x, y
}
func createWidget() {
	class := up("WPMMonitorFloating130")
	wc := WClass{Proc: syscall.NewCallback(widgetWnd), Instance: instance, Cursor: call(u, "LoadCursorW", 0, 32512), Class: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(u, "RegisterClassExW", ptr(&wc))
	widgetDPI = dpi
	x, y := widgetPlacement(store.WidgetX, store.WidgetY, store.WidgetPosition)
	w, h := widgetSize()
	// WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE, WS_POPUP.
	widget = call(u, "CreateWindowExW", 0x08000088, class, up("WPM Monitor — Live WPM"), 0x80000000, i(x), i(y), i(w), i(h), 0, 0, instance, 0)
	if widget == 0 {
		widgetFailed = true
		return
	}
	if d := int(call(u, "GetDpiForWindow", widget)); d > 0 {
		widgetDPI = d
	}
	x, y = widgetPlacement(store.WidgetX, store.WidgetY, store.WidgetPosition)
	w, h = widgetSize()
	call(u, "SetWindowPos", widget, ^uintptr(0), i(x), i(y), i(w), i(h), 0x10)
	widgetRegion(widget)
	if !store.WidgetHidden {
		call(u, "ShowWindow", widget, 4)
	} // SW_SHOWNOACTIVATE
	updateWidget()
}
func setWidgetVisible(on bool) {
	if widget == 0 {
		return
	}
	store.WidgetHidden = !on
	if on {
		var r Rect
		call(u, "GetWindowRect", widget, ptr(&r))
		x, y := widgetPlacement(int(r.L), int(r.T), true)
		w, h := widgetSize()
		call(u, "SetWindowPos", widget, ^uintptr(0), i(x), i(y), i(w), i(h), 0x10)
		call(u, "ShowWindow", widget, 4)
		updateWidget()
		call(u, "InvalidateRect", widget, 0, 0)
	} else {
		call(u, "ShowWindow", widget, 0)
	}
	save()
	invalidate()
}
func updateWidget() {
	now := nowSec()
	v, _ := tracker.live(now)
	active := tracker.connected && now-tracker.last <= store.Idle
	widgetReading.update(v, active, running)
	sig := fmt.Sprintf("%s/%s/%t/%t", widgetReading.value(), widgetReading.state, store.English, store.Dark)
	if sig != widgetSignature {
		widgetSignature = sig
		if widget != 0 && !store.WidgetHidden {
			call(u, "InvalidateRect", widget, 0, 0)
		}
		invalidate()
	}
}
func widgetStateText() string {
	switch widgetReading.state {
	case "live":
		return tr("即時原始速度", "Live gross speed")
	case "paused":
		return tr("已暫停 · 上次速度", "Paused · last speed")
	case "warmup":
		return tr("累積中 · 上次速度", "Sampling · last speed")
	default:
		return tr("閒置 · 上次速度", "Idle · last speed")
	}
}
func rememberWidget(h uintptr) {
	var r Rect
	if call(u, "GetWindowRect", h, ptr(&r)) != 0 {
		store.WidgetX = int(r.L)
		store.WidgetY = int(r.T)
		store.WidgetPosition = true
		save()
	}
}
func widgetMenu(h uintptr) {
	m := call(u, "CreatePopupMenu")
	if m == 0 {
		return
	}
	defer call(u, "DestroyMenu", m)
	call(u, "AppendMenuW", m, 0, 1, up(tr("開啟主視窗", "Open dashboard")))
	s := tr("暫停監測", "Pause monitoring")
	if !running {
		s = tr("繼續監測", "Resume monitoring")
	}
	call(u, "AppendMenuW", m, 0, 2, up(s))
	call(u, "AppendMenuW", m, 0, 3, up(tr("隱藏小工具", "Hide widget")))
	call(u, "AppendMenuW", m, 0, 4, up(tr("重設小工具位置", "Reset widget position")))
	var p Point
	call(u, "GetCursorPos", ptr(&p))
	// Explicit context-menu action only. The widget itself never activates on click.
	r := call(u, "TrackPopupMenu", m, 0x102, i(int(p.X)), i(int(p.Y)), 0, h, 0)
	switch r {
	case 1:
		show()
	case 2:
		toggle()
	case 3:
		setWidgetVisible(false)
	case 4:
		x, y := widgetPlacement(0, 0, false)
		w, hh := widgetSize()
		call(u, "SetWindowPos", h, ^uintptr(0), i(x), i(y), i(w), i(hh), 0x10)
		rememberWidget(h)
	}
}
func widgetWnd(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x000f:
		paintWidget(h)
		return 0
	case 0x0014:
		return 1
	case 0x0021:
		return 3 // MA_NOACTIVATE
	case 0x0201:
		var r Rect
		call(u, "GetCursorPos", ptr(&widgetGrab))
		call(u, "GetWindowRect", h, ptr(&r))
		widgetOrigin = Point{r.L, r.T}
		widgetDrag = true
		call(u, "SetCapture", h)
		return 0
	case 0x0200:
		if widgetDrag {
			var p Point
			call(u, "GetCursorPos", ptr(&p))
			call(u, "SetWindowPos", h, 0, i(int(widgetOrigin.X+p.X-widgetGrab.X)), i(int(widgetOrigin.Y+p.Y-widgetGrab.Y)), 0, 0, 0x15)
		}
		return 0
	case 0x0202, 0x0215, 0x001f:
		if widgetDrag {
			widgetDrag = false
			call(u, "ReleaseCapture")
			var r Rect
			call(u, "GetWindowRect", h, ptr(&r))
			x, y := widgetPlacement(int(r.L), int(r.T), true)
			ww, hh := widgetSize()
			call(u, "SetWindowPos", h, ^uintptr(0), i(x), i(y), i(ww), i(hh), 0x10)
			rememberWidget(h)
		}
		return 0
	case 0x0205:
		widgetMenu(h)
		return 0
	case 0x02e0:
		if d := int(w & 0xffff); d > 0 {
			widgetDPI = d
		}
		r := nativeValue[Rect](l)
		ww, hh := widgetSize()
		call(u, "SetWindowPos", h, 0, i(int(r.L)), i(int(r.T)), i(ww), i(hh), 0x14)
		widgetRegion(h)
		call(u, "InvalidateRect", h, 0, 0)
		return 0
	case 0x007e: // display configuration changed
		if widget != 0 && !store.WidgetHidden {
			var r Rect
			call(u, "GetWindowRect", h, ptr(&r))
			x, y := widgetPlacement(int(r.L), int(r.T), true)
			ww, hh := widgetSize()
			call(u, "SetWindowPos", h, ^uintptr(0), i(x), i(y), i(ww), i(hh), 0x10)
			rememberWidget(h)
		}
		return 0
	case 0x0010:
		setWidgetVisible(false)
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), w, l)
}
func paintWidget(h uintptr) {
	var ps Paint
	dc := call(u, "BeginPaint", h, ptr(&ps))
	defer call(u, "EndPaint", h, ptr(&ps))
	var r Rect
	call(u, "GetClientRect", h, ptr(&r))
	pw, ph := int(r.R), int(r.B)
	if pw <= 0 || ph <= 0 {
		return
	}
	mem := call(g, "CreateCompatibleDC", dc)
	if mem == 0 {
		return
	}
	defer call(g, "DeleteDC", mem)
	bmp := call(g, "CreateCompatibleBitmap", dc, i(pw), i(ph))
	if bmp == 0 {
		return
	}
	old := call(g, "SelectObject", mem, bmp)
	defer func() { call(g, "SelectObject", mem, old); call(g, "DeleteObject", bmp) }()
	palette()
	b := call(g, "CreateSolidBrush", uintptr(card))
	call(u, "FillRect", mem, ptr(&r), b)
	call(g, "DeleteObject", b)
	scale := float64(widgetDPI) / 96
	c := Canvas{mem, scale, int(float64(pw) / scale), int(float64(ph) / scale), map[string]uintptr{}}
	c.rect(0, 0, c.w, c.h, 10, card, border)
	accent := muted
	if widgetReading.state == "live" {
		accent = green
	}
	c.rect(12, 13, 7, 7, 4, accent, accent)
	c.text(26, 6, c.w-36, 22, widgetStateText(), 11, 600, muted, 0)
	c.text(12, 30, 117, 43, widgetReading.value(), 30, 700, fg, 0)
	c.text(150, 40, 64, 28, "WPM", 12, 650, blue, 0)
	c.text(12, 76, c.w-24, 18, tr("滑動10秒 · 至少20鍵", "Sliding 10 s · ≥20 keys"), 11, 400, muted, 0)
	call(g, "BitBlt", dc, 0, 0, i(pw), i(ph), mem, 0, 0, 0x00cc0020)
	for _, f := range c.fonts {
		call(g, "DeleteObject", f)
	}
}
