//go:build windows

package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")

var procs = map[string]*syscall.LazyProc{}
var strRing [128]*uint16
var strIndex int

func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	key := d.Name + "/" + n
	p := procs[key]
	if p == nil {
		p = d.NewProc(n)
		procs[key] = p
	}
	r, _, _ := p.Call(a...)
	return r
}
func up(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	strRing[strIndex%len(strRing)] = p
	strIndex++
	return uintptr(unsafe.Pointer(p))
}
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func i(v int) uintptr         { return uintptr(v) }

// Copy native callback payloads through the OS instead of manufacturing a Go
// pointer from LPARAM. These payloads belong to Windows for the callback only.
func nativeValue[T any](address uintptr) T {
	var value T
	call(k, "RtlMoveMemory", ptr(&value), address, unsafe.Sizeof(value))
	return value
}

type Point struct{ X, Y int32 }
type Rect struct{ L, T, R, B int32 }
type Msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	T       uint32
	P       Point
	Private uint32
}
type Paint struct {
	DC                 uintptr
	Erase              int32
	R                  Rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type WClass struct {
	Size, Style                                                uint32
	Proc                                                       uintptr
	ClsExtra, WndExtra                                         int32
	Instance, Icon, Cursor, Background, Menu, Class, SmallIcon uintptr
}
type RawDevice struct {
	Page, Usage uint16
	Flags       uint32
	Target      uintptr
}
type Notify struct {
	Size                uint32
	H                   uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	Balloon             uintptr
}
type MinMax struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack Point }

const trayMsg = 0x8001

var hwnd, instance, appIcon uintptr
var taskbarCreated uint32
var nid Notify
var trayOK bool
var store Store
var tracker Tracker
var folder string
var start = time.Now()
var running = true
var dragging = false
var quit = false
var tab = 0
var period = 7
var offset = 0
var trendOffset int
var trendPlot, trendScroll Rect
var trendDragMode, trendStartX, trendStartOffset, trendGrab int

func inRect(r Rect, x, y int) bool {
	return x >= int(r.L) && x < int(r.R) && y >= int(r.T) && y < int(r.B)
}
func currentLimit() int { return trendLimit(viewStore(), period, time.Now()) }
func setTrendOffset(v int) {
	v = trendClamp(v, currentLimit())
	if v != trendOffset {
		trendOffset = v
		invalidate()
	}
}
func thumbWidth() int {
	w := int(trendScroll.R - trendScroll.L)
	return min(w, max(24*dpi/96, w*period/(period+currentLimit())))
}
func thumbLeft() int {
	l := currentLimit()
	if l == 0 {
		return int(trendScroll.L)
	}
	return int(trendScroll.L) + (int(trendScroll.R-trendScroll.L)-thumbWidth())*(l-trendOffset)/l
}
func moveThumb(x int) {
	setTrendOffset(trendScrollOffset(x-trendGrab, int(trendScroll.L), int(trendScroll.R-trendScroll.L)-thumbWidth(), currentLimit()))
}

var inputState InputState
var legacyView bool
var archiveID string
var importOnly bool
var rhythmDistribution bool
var dataDirFlag string
var isolated bool
var inputDirty bool
var dashboardDate string
var lastSave = time.Now()
var dpi = 96
var hits []Hit
var saveErr string

func tr(zh, en string) string {
	if store.English {
		return en
	}
	return zh
}
func nowSec() float64 { return time.Since(start).Seconds() }
func dateNow() string { return time.Now().Format("2006-01-02") }
func save() {
	previousErr := saveErr
	if e := saveStore(folder, &store); e != nil {
		saveErr = e.Error()
	} else {
		saveErr = ""
	}
	lastSave = time.Now()
	if saveErr != previousErr {
		inputDirty = true
	}
}
func load() error {
	folder = filepath.Join(os.Getenv("LOCALAPPDATA"), "WPM Monitor 1.4")
	legacyPath := filepath.Join(os.Getenv("LOCALAPPDATA"), "WPM Monitor 1.2", "statistics.json")
	if dataDirFlag != "" {
		folder = dataDirFlag
		legacyPath = ""
		isolated = true
	}
	var err error
	folder, err = filepath.Abs(folder)
	if err != nil {
		return err
	}
	store, err = loadStore(folder, legacyPath)
	if err != nil {
		return err
	}
	if !isolated {
		if err = importOtherLegacy(&store, folder, os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")); err != nil {
			return err
		}
	}
	tracker.S = &store
	return nil
}
func viewStore() *Store {
	if !legacyView {
		return &store
	}
	x := store
	x.Days, _, _, _ = store.dataset(selectedDataset())
	return &x
}
func speedValid(d *Day) bool {
	if legacyView {
		_, ok, _, _ := store.dataset(selectedDataset())
		return ok && d.Active >= 1 && d.SpeedKeys >= 5
	}
	return d.valid()
}
func sampleBasis() string {
	if legacyView {
		return datasetName() + tr(" · 原樣匯入，缺少的指標不推算", " · Imported as-is; unavailable metrics not inferred")
	}
	return tr("日常 ≥20 區間輸入鍵 / ≥5秒；即時與峰值：完整滑動10秒", "Daily ≥20 interval keys / ≥5 s; live & peak: full sliding 10 s")
}
func register(on bool) bool {
	d := RawDevice{Page: 1, Usage: 6, Flags: 0x2100, Target: hwnd}
	if !on {
		d.Flags = 1
		d.Target = 0
	}
	return call(u, "RegisterRawInputDevices", ptr(&d), 1, unsafe.Sizeof(d)) != 0
}
func toggle() {
	tracker.reset()
	inputState.clear()
	if running {
		register(false)
		running = false
	} else {
		running = register(true)
	}
	save()
	updateWidget()
	invalidate()
}
func invalidate() {
	if !dragging && call(u, "IsWindowVisible", hwnd) != 0 {
		call(u, "InvalidateRect", hwnd, 0, 0)
	}
}
func show() { call(u, "ShowWindow", hwnd, 9); call(u, "SetForegroundWindow", hwnd); invalidate() }
func hide() {
	if trayOK {
		call(u, "ShowWindow", hwnd, 0)
	} else {
		call(u, "ShowWindow", hwnd, 6)
	}
}
func setupTray() {
	nid = Notify{H: hwnd, ID: 1, Flags: 7, Callback: trayMsg, Icon: appIcon}
	nid.Size = uint32(unsafe.Sizeof(nid))
	copy(nid.Tip[:], syscall.StringToUTF16("WPM Monitor"))
	trayOK = call(sh, "Shell_NotifyIconW", 0, ptr(&nid)) != 0
}
func trayMenu() {
	m := call(u, "CreatePopupMenu")
	call(u, "AppendMenuW", m, 0, 1, up(tr("開啟 WPM Monitor", "Open WPM Monitor")))
	s := tr("暫停監測", "Pause monitoring")
	if !running {
		s = tr("繼續監測", "Resume monitoring")
	}
	call(u, "AppendMenuW", m, 0, 2, up(s))
	ws := tr("隱藏即時速度小工具", "Hide live widget")
	if store.WidgetHidden {
		ws = tr("顯示即時速度小工具", "Show live widget")
	}
	call(u, "AppendMenuW", m, 0, 4, up(ws))
	call(u, "AppendMenuW", m, 0, 3, up(tr("結束程式", "Exit")))
	var p Point
	call(u, "GetCursorPos", ptr(&p))
	call(u, "SetForegroundWindow", hwnd)
	r := call(u, "TrackPopupMenu", m, 0x102, i(int(p.X)), i(int(p.Y)), 0, hwnd, 0)
	call(u, "DestroyMenu", m)
	switch r {
	case 1:
		show()
	case 2:
		toggle()
	case 4:
		setWidgetVisible(store.WidgetHidden)
	case 3:
		quit = true
		call(u, "DestroyWindow", hwnd)
	}
}
func raw(l uintptr) {
	if !running {
		return
	}
	var n uint32
	call(u, "GetRawInputData", l, 0x10000003, 0, ptr(&n), 24)
	if n < 40 || n > 4096 {
		return
	}
	b := make([]byte, n)
	r := call(u, "GetRawInputData", l, 0x10000003, ptr(&b[0]), ptr(&n), 24)
	if r < 40 || r == 0xffffffff {
		return
	}
	if *(*uint32)(unsafe.Pointer(&b[0])) != 1 {
		return
	}
	device, scan, v, flags, ok := decodeRawKeyboard(b[:r])
	if ok {
		acceptInput(device, scan, v, flags)
	}
}
func acceptInput(device uintptr, scan, v, flags uint16) {
	if kind := inputState.input(device, scan, v, flags); kind >= 0 {
		// Use the message's arrival time so a delayed paint or popup menu does
		// not compress queued physical input into an implausibly fast burst.
		age := uint32(call(k, "GetTickCount64")) - uint32(call(u, "GetMessageTime"))
		now := nowSec()
		if age < 60000 {
			now = math.Max(0, now-float64(age)/1000)
		}
		tracker.event(dateNow(), now, kind)
		inputDirty = true
	}
}

func exportCSV() {
	p := filepath.Join(folder, "typing-statistics-"+time.Now().Format("20060102-150405")+".csv")
	f, e := os.Create(p)
	if e != nil {
		call(u, "MessageBoxW", hwnd, up(e.Error()), up("WPM Monitor"), 0x10)
		return
	}
	f.Write([]byte{0xef, 0xbb, 0xbf})
	err := writeDatasetCSV(f, &store, selectedDataset())
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		call(u, "MessageBoxW", hwnd, up(err.Error()), up("WPM Monitor"), 0x10)
		return
	}
	call(u, "MessageBoxW", hwnd, up(tr("CSV 已匯出：\n", "CSV exported:\n")+p), up("WPM Monitor"), 0x40)
}
func dates() []string { return datasetDates(viewStore().Days) }
func wnd(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x00fe:
		if w == 2 {
			inputState.remove(l)
		}
	case 0x00ff:
		raw(l)
	case 0x000f:
		paint(h)
		return 0
	case 0x0014:
		return 1
	case 0x0005:
		invalidate()
		return 0
	case 0x0113:
		if w == 2 {
			updateWidget()
			return 0
		}
		tracker.tick(nowSec(), dateNow())
		if time.Since(lastSave) > 15*time.Second {
			save()
		}
		if inputDirty || dashboardDate != dateNow() {
			invalidate()
			inputDirty = false
			dashboardDate = dateNow()
		}
		return 0
	case 0x0231:
		dragging = true
		return 0
	case 0x0232:
		dragging = false
		invalidate()
		return 0
	case 0x02e0:
		dpi = int(w & 0xffff)
		r := nativeValue[Rect](l)
		call(u, "SetWindowPos", h, 0, i(int(r.L)), i(int(r.T)), i(int(r.R-r.L)), i(int(r.B-r.T)), 0x14)
		invalidate()
		return 0
	case 0x0024:
		p := nativeValue[MinMax](l)
		p.MinTrack = Point{int32(1050 * dpi / 96), int32(800 * dpi / 96)}
		call(k, "RtlMoveMemory", l, ptr(&p), unsafe.Sizeof(p))
		return 0
	case 0x0201: // left button down
		x, y := int(int16(l&0xffff)), int(int16((l>>16)&0xffff))
		if tab == 1 && currentLimit() > 0 {
			if inRect(trendScroll, x, y) {
				trendDragMode = 2
				left, width := thumbLeft(), thumbWidth()
				if x >= left && x < left+width {
					trendGrab = x - left
				} else {
					trendGrab = width / 2
				}
				call(u, "SetCapture", h)
				moveThumb(x)
				return 0
			}
			if inRect(trendPlot, x, y) {
				trendDragMode = 1
				trendStartX = x
				trendStartOffset = trendOffset
				call(u, "SetCapture", h)
				return 0
			}
		}
	case 0x0200: // mouse move
		if trendDragMode != 0 {
			x := int(int16(l & 0xffff))
			if trendDragMode == 1 {
				setTrendOffset(trendDrag(trendStartOffset, x-trendStartX, int(trendPlot.R-trendPlot.L), period, currentLimit()))
			} else {
				moveThumb(x)
			}
			return 0
		}
	case 0x0215, 0x001f: // capture lost / cancel
		if trendDragMode != 0 {
			trendDragMode = 0
			if m == 0x001f {
				call(u, "ReleaseCapture")
			}
		}
	case 0x020a, 0x020e: // mouse wheels
		if tab == 1 {
			p := Point{int32(int16(l & 0xffff)), int32(int16((l >> 16) & 0xffff))}
			call(u, "ScreenToClient", h, ptr(&p))
			if inRect(trendPlot, int(p.X), int(p.Y)) || inRect(trendScroll, int(p.X), int(p.Y)) {
				delta := int(int16((w >> 16) & 0xffff))
				if delta != 0 {
					step := max(1, int(math.Abs(float64(delta)))/120)
					if delta < 0 {
						step = -step
					}
					if m == 0x020e {
						step = -step
					}
					setTrendOffset(trendOffset + step)
				}
				return 0
			}
		}
	case 0x0202:
		if trendDragMode != 0 {
			trendDragMode = 0
			call(u, "ReleaseCapture")
			return 0
		}
		x, y := int(int16(l&0xffff)), int(int16((l>>16)&0xffff))
		for _, b := range hits {
			if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
				b.fn()
				invalidate()
				break
			}
		}
		return 0
	case 0x0010:
		if !quit && trayOK {
			hide()
			return 0
		}
	case 0x0002:
		if widget != 0 {
			call(u, "DestroyWindow", widget)
			widget = 0
		}
		tracker.reset()
		save()
		register(false)
		call(sh, "Shell_NotifyIconW", 2, ptr(&nid))
		call(u, "PostQuitMessage", 0)
		return 0
	case 0x0011:
		tracker.reset()
		save()
		return 1
	case trayMsg:
		switch l & 0xffff {
		case 0x0202, 0x0203:
			show()
		case 0x0205, 0x007b:
			trayMenu()
		}
		return 0
	}
	if m == taskbarCreated && taskbarCreated != 0 {
		setupTray()
		return 0
	}
	return call(u, "DefWindowProcW", h, uintptr(m), w, l)
}
func main() {
	runtime.LockOSThread()
	call(u, "SetProcessDpiAwarenessContext", ^uintptr(3))
	flag.StringVar(&dataDirFlag, "data-dir", "", "Use an isolated aggregate-data folder; no legacy import")
	flag.BoolVar(&importOnly, "import-only", false, "Import legacy aggregates without opening any windows")
	flag.Parse()
	// Acquire the monitor lock before loading/importing or writing any data.
	folder = filepath.Join(os.Getenv("LOCALAPPDATA"), "WPM Monitor 1.4")
	if dataDirFlag != "" {
		folder = dataDirFlag
		isolated = true
	}
	var pathErr error
	folder, pathErr = filepath.Abs(folder)
	if pathErr != nil {
		startupError(pathErr)
		return
	}
	// Import-only reads atomically saved legacy files; it need not stop the
	// older monitor. The data lock still prevents writes beside a running v1.4.
	mutexName := fmt.Sprintf("Local\\WPMMonitor-data-%x", sha256.Sum256([]byte(strings.ToLower(filepath.Clean(folder)))))
	mutex, _, mutexErr := k.NewProc("CreateMutexW").Call(0, 0, up(mutexName))
	if mutex == 0 {
		startupError(fmt.Errorf("unable to acquire monitor mutex"))
		return
	}
	if mutexErr == syscall.Errno(183) {
		call(k, "CloseHandle", mutex)
		startupError(fmt.Errorf("WPM Monitor is already running; exit the previous version through its tray first"))
		return
	}
	defer call(k, "CloseHandle", mutex)
	if !isolated && !importOnly {
		monitorMutex, _, monitorErr := k.NewProc("CreateMutexW").Call(0, 0, up("Local\\WPMMonitor-v120"))
		if monitorMutex == 0 {
			startupError(fmt.Errorf("unable to acquire monitor mutex"))
			return
		}
		if monitorErr == syscall.Errno(183) {
			call(k, "CloseHandle", monitorMutex)
			startupError(fmt.Errorf("WPM Monitor is already running; exit the previous version through its tray first"))
			return
		}
		defer call(k, "CloseHandle", monitorMutex)
	}
	if err := load(); err != nil {
		startupError(err)
		return
	}
	if importOnly {
		if err := saveStore(folder, &store); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Imported legacy aggregates: %d datasets, %d daily records. Current v1.4 days: %d.\n", legacyDatasetCount(), legacyRecordCount(), len(store.Days))
		return
	}
	instance = call(k, "GetModuleHandleW", 0)
	appIcon = call(u, "LoadIconW", instance, 101)
	if appIcon == 0 {
		appIcon = call(u, "LoadIconW", 0, 32512)
	}
	class := up("WPMMonitor120")
	wc := WClass{Style: 0, Proc: syscall.NewCallback(wnd), Instance: instance, Icon: appIcon, SmallIcon: appIcon, Cursor: call(u, "LoadCursorW", 0, 32512), Class: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(u, "RegisterClassExW", ptr(&wc))
	dpi = int(call(u, "GetDpiForSystem"))
	if dpi < 96 {
		dpi = 96
	}
	hwnd = call(u, "CreateWindowExW", 0, class, up(windowTitle()), 0x00cf0000, 0x80000000, 0x80000000, i(1120*dpi/96), i(820*dpi/96), 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	d := int(call(u, "GetDpiForWindow", hwnd))
	if d > 0 {
		dpi = d
	}
	taskbarCreated = uint32(call(u, "RegisterWindowMessageW", up("TaskbarCreated")))
	setupTray()
	running = register(true)
	call(u, "SetTimer", hwnd, 1, 1000, 0)
	createWidget()
	call(u, "SetTimer", hwnd, 2, 500, 0)
	show()
	var msg Msg
	for {
		r := int32(call(u, "GetMessageW", ptr(&msg), 0, 0, 0))
		if r <= 0 {
			break
		}
		call(u, "TranslateMessage", ptr(&msg))
		call(u, "DispatchMessageW", ptr(&msg))
	}
}

// Rendering uses native DPI-scaled GDI fonts and a double-buffered client surface.
type Color uint32

func rgb(r, g, b uint32) Color { return Color(r | g<<8 | b<<16) }

var bg, card, fg, muted, border, blue, green, soft, track Color

func palette() {
	if store.Dark {
		bg = rgb(22, 25, 32)
		card = rgb(33, 38, 48)
		fg = rgb(237, 241, 249)
		muted = rgb(161, 174, 193)
		border = rgb(53, 61, 75)
		blue = rgb(105, 166, 255)
		green = rgb(80, 207, 145)
		soft = rgb(43, 61, 89)
		track = rgb(51, 59, 71)
	} else {
		bg = rgb(242, 245, 249)
		card = rgb(255, 255, 255)
		fg = rgb(23, 33, 49)
		muted = rgb(95, 108, 129)
		border = rgb(223, 229, 239)
		blue = rgb(36, 110, 227)
		green = rgb(20, 143, 92)
		soft = rgb(230, 239, 255)
		track = rgb(232, 237, 246)
	}
}

type Hit struct {
	x, y, w, h int
	fn         func()
}
type Canvas struct {
	dc    uintptr
	s     float64
	w, h  int
	fonts map[string]uintptr
}

func (c *Canvas) p(x int) int { return int(math.Round(float64(x) * c.s)) }
func (c *Canvas) rect(x, y, w, h, r int, col, edge Color) {
	b := call(g, "CreateSolidBrush", uintptr(col))
	pen := call(g, "CreatePen", 0, 1, uintptr(edge))
	ob := call(g, "SelectObject", c.dc, b)
	op := call(g, "SelectObject", c.dc, pen)
	call(g, "RoundRect", c.dc, i(c.p(x)), i(c.p(y)), i(c.p(x+w)), i(c.p(y+h)), i(c.p(r*2)), i(c.p(r*2)))
	call(g, "SelectObject", c.dc, ob)
	call(g, "SelectObject", c.dc, op)
	call(g, "DeleteObject", b)
	call(g, "DeleteObject", pen)
}
func (c *Canvas) text(x, y, w, h int, s string, sz, weight int, col Color, align uint32) {
	key := fmt.Sprintf("%d/%d", sz, weight)
	font := c.fonts[key]
	if font == 0 {
		font = call(g, "CreateFontW", i(-c.p(sz)), 0, 0, 0, i(weight), 0, 0, 0, 1, 0, 0, 5, 0, up("Segoe UI"))
		c.fonts[key] = font
	}
	old := call(g, "SelectObject", c.dc, font)
	call(g, "SetBkMode", c.dc, 1)
	call(g, "SetTextColor", c.dc, uintptr(col))
	r := Rect{int32(c.p(x)), int32(c.p(y)), int32(c.p(x + w)), int32(c.p(y + h))}
	call(u, "DrawTextW", c.dc, up(s), ^uintptr(0), ptr(&r), uintptr(align|0x20|0x4|0x800|0x8000))
	call(g, "SelectObject", c.dc, old)
}
func (c *Canvas) line(x, y, x2, y2, width int, col Color) {
	pen := call(g, "CreatePen", 0, i(max(1, c.p(width))), uintptr(col))
	old := call(g, "SelectObject", c.dc, pen)
	call(g, "MoveToEx", c.dc, i(c.p(x)), i(c.p(y)), 0)
	call(g, "LineTo", c.dc, i(c.p(x2)), i(c.p(y2)))
	call(g, "SelectObject", c.dc, old)
	call(g, "DeleteObject", pen)
}
func (c *Canvas) button(x, y, w, h int, s string, active bool, fn func()) {
	co, tx := card, fg
	if active {
		co = blue
		tx = rgb(255, 255, 255)
	}
	c.rect(x, y, w, h, 10, co, co)
	c.text(x+3, y, w-6, h, s, 14, 600, tx, 1)
	hits = append(hits, Hit{c.p(x), c.p(y), c.p(w), c.p(h), fn})
}
func (c *Canvas) metric(x, y, w, h int, label, value, unit, sub string, accent Color) {
	c.rect(x, y, w, h, 17, card, border)
	c.rect(x+18, y+18, 7, 24, 3, accent, accent)
	c.text(x+34, y+15, w-50, 30, label, 16, 600, muted, 0)
	c.text(x+18, y+46, w-36, 54, value, 34, 650, fg, 0)
	c.text(x+18, y+102, w-36, 24, unit, 14, 600, accent, 0)
	if h >= 158 {
		c.text(x+18, y+132, w-36, 20, sub, 12, 400, muted, 0)
	}
}
func (c *Canvas) header() {
	c.rect(20, 18, 42, 42, 12, blue, blue)
	white := rgb(255, 255, 255)
	c.rect(27, 32, 28, 17, 4, white, white)
	for a := 0; a < 5; a++ {
		for b := 0; b < 2; b++ {
			c.rect(30+a*5, 35+b*4, 3, 2, 1, blue, blue)
		}
	}
	c.rect(35, 44, 12, 2, 1, blue, blue)
	c.line(29, 29, 36, 25, 2, white)
	c.line(36, 25, 42, 28, 2, white)
	c.line(42, 28, 51, 23, 2, white)
	c.text(75, 15, 230, 44, "WPM Monitor", 25, 700, fg, 0)
	status := tr("● 監測中", "● Monitoring")
	if !running {
		status = tr("● 已暫停", "● Paused")
	}
	c.text(275, 19, 150, 36, status, 14, 600, green, 0)
	x := c.w - 20
	for _, b := range []struct {
		w int
		s string
		a bool
		f func()
	}{{138, tr("隱藏至系統匣", "Hide to tray"), true, hide}, {72, tr("EN", "中文"), false, func() { store.English = !store.English; save() }}, {82, tr("深色", "Dark"), false, func() { store.Dark = !store.Dark; save() }}, {82, tr("暫停", "Pause"), false, toggle}} {
		if b.w == 82 && b.s == tr("深色", "Dark") && store.Dark {
			b.s = tr("淺色", "Light")
		}
		if b.s == tr("暫停", "Pause") && !running {
			b.s = tr("繼續", "Resume")
		}
		x -= b.w
		c.button(x, 20, b.w, 36, b.s, b.a, b.f)
		x -= 8
	}
	c.line(20, 72, c.w-20, 72, 1, border)
	labels := []string{tr("總覽", "Overview"), tr("趨勢分析", "Trends"), tr("歷史紀錄", "History"), tr("設定", "Settings")}
	for j, s := range labels {
		n := j
		xx := 20 + j*140
		c.button(xx, 83, 132, 39, s, j == tab, func() { tab = n; offset = 0 })
	}
	dataset := tr("資料：v1.4", "Data: v1.4")
	if legacyView {
		dataset = tr("資料：", "Data: ") + datasetName()
	}
	c.button(c.w-235, 83, 215, 39, dataset, false, cycleDataset)
	c.line(20, 132, c.w-20, 132, 1, border)
}
func val(v float64, valid bool) string {
	if !valid {
		return "—"
	}
	return fmt.Sprintf("%.1f", v)
}
func (c *Canvas) overview() {
	d := viewStore().aggregate(1, time.Now())
	r := d.rhythm()
	w := (c.w - 64) / 3
	h := max(170, min(190, (c.h-330)/2))
	y := 180
	live := widgetReading.Last
	basis := fmt.Sprintf("%d / %.1f s", d.SpeedKeys, d.Active)
	rhythmBasis := fmt.Sprintf("n=%d/%d · %.0f%%", r.Count, r.Total, r.Retained*100)
	title := tr("今日總覽 · v1.4", "Today's overview · v1.4")
	if legacyView {
		title = tr("匯入的舊版紀錄 · ", "Imported legacy records · ") + datasetName()
	}
	c.text(20, 139, c.w-40, 33, title, 20, 650, fg, 0)
	items := []struct {
		l, v, u, s string
		co         Color
	}{
		{tr("即時原始速度", "Live gross speed"), val(live, live > 0), tr("10秒 WPM · 目前監測", "10 s WPM · current monitor"), widgetStateText(), blue},
		{tr("日常原始 WPM", "Daily gross WPM"), val(gross(d.SpeedKeys, d.Active), speedValid(&d)), "WPM", basis, blue},
		{tr("日常估算淨 WPM", "Daily estimated net WPM"), val(net(d.SpeedKeys, d.SpeedCorrections, d.Active), speedValid(&d)), "WPM", tr("每次退格暫估扣1鍵", "Backspace estimate: −1 each"), green},
		{tr("IKI 節奏估算", "IKI rhythm estimate"), val(r.WPM, r.Valid && !legacyView), "WPM", rhythmBasis, green},
		{tr("今日實體輸入鍵", "Physical input keys today"), strconv.FormatInt(d.Keys, 10), keyBasis(), fmt.Sprintf("%s %d + %d", tr("退格", "BS"), d.Backspace, d.Repeat), blue},
		{tr("確認區間時間", "Confirmed interval time"), durationText(d.Active), tr("時 : 分 : 秒", "h : m : s"), tr("不加尾端閒置", "No trailing idle time"), blue},
	}
	for j, v := range items {
		c.metric(20+(j%3)*(w+12), y+(j/3)*(h+12), w, h, v.l, v.v, v.u, v.s, v.co)
	}
	yy := y + 2*(h+12)
	c.rect(20, yy, c.w-40, 102, 15, card, border)
	ratio := val(correctionRate(d.Keys, d.Backspace+d.Repeat), d.Keys > 0 && correctionsAvailable())
	c.text(36, yy+7, c.w-72, 26, tr("退格／100輸入鍵：", "Backspaces / 100 input keys: ")+ratio+tr("（不是文字準確率）", " (not text accuracy)"), 14, 600, fg, 0)
	c.text(36, yy+36, c.w-72, 24, sampleBasis(), 12, 400, muted, 0)
	c.text(36, yy+65, c.w-72, 24, fmt.Sprintf(tr("已匯入%d筆舊紀錄；右上切換資料。IKI：≥30區間／≥5秒／≥70%%", "Imported %d legacy records; switch Data above. IKI: ≥30 intervals / ≥5 s / ≥70%%"), legacyRecordCount()), 12, 400, muted, 0)
}
func (c *Canvas) trends() {
	c.text(20, 139, c.w-280, 35, tr("趨勢分析", "Typing trends"), 21, 650, fg, 0)
	c.button(c.w-212, 142, 90, 32, tr("近 7 日", "7 days"), period == 7, func() { period = 7; setTrendOffset(trendOffset) })
	c.button(c.w-116, 142, 96, 32, tr("近 30 日", "30 days"), period == 30, func() { period = 30; setTrendOffset(trendOffset) })
	trendOffset = trendClamp(trendOffset, currentLimit())
	end := time.Now().AddDate(0, 0, -trendOffset)
	begin := end.AddDate(0, 0, 1-period)
	d := viewStore().aggregate(period, end)
	c.text(20, 176, c.w-40, 25, fmt.Sprintf("%s %s WPM     ·     P90 %s WPM     ·     %s %s WPM", tr("中位數", "Median"), percentileText(&d, .5), percentileText(&d, .9), peakLabel(), val(d.Peak, d.Peak > 0)), 15, 600, muted, 0)
	basis := tr("分布／P90：完整非重疊10秒，≥20鍵；峰值：滑動10秒，≥20鍵", "Distribution/P90: full non-overlapping 10 s, ≥20 keys; peak: sliding 10 s, ≥20 keys")
	if legacyView {
		basis = sampleBasis()
	}
	c.text(20, 200, c.w-40, 22, basis, 12, 400, muted, 0)
	y := 230
	h := max(160, (c.h-y-32)*53/100)
	w := c.w - 40
	c.rect(20, y, w, h, 16, card, border)
	c.text(38, y+8, w-36, 29, tr("每日 WPM 趨勢", "Daily WPM trend"), 16, 650, fg, 0)
	c.text(c.w-220, y+8, 90, 29, tr("● 原始", "● Gross"), 12, 500, blue, 2)
	c.text(c.w-124, y+8, 80, 29, tr("● 淨速度", "● Net"), 12, 500, green, 2)
	left, top, right, bottom := 70, y+60, c.w-45, y+h-58
	c.text(38, y+35, w-76, 20, begin.Format("2006/01/02")+"  –  "+end.Format("2006/01/02"), 12, 500, muted, 0)
	trendPlot = Rect{int32(c.p(left)), int32(c.p(top)), int32(c.p(right)), int32(c.p(bottom + 20))}
	var peak float64 = 40
	ds := make([]*Day, period)
	for j := 0; j < period; j++ {
		ds[j] = viewStore().Days[end.AddDate(0, 0, j-period+1).Format("2006-01-02")]
		if ds[j] != nil && speedValid(ds[j]) {
			peak = math.Max(peak, gross(ds[j].SpeedKeys, ds[j].Active))
		}
	}
	peak = math.Ceil(peak/20) * 20
	for j := 0; j <= 4; j++ {
		yy := bottom - (bottom-top)*j/4
		c.line(left, yy, right, yy, 1, border)
		c.text(25, yy-10, 38, 20, fmt.Sprintf("%.0f", peak*float64(j)/4), 11, 400, muted, 2)
	}
	for j := 0; j < period; j++ {
		xx := left + (right-left)*j/(period-1)
		if period == 7 || j%5 == 0 || j == period-1 {
			c.text(xx-24, bottom+4, 48, 20, end.AddDate(0, 0, j-period+1).Format("01/02"), 11, 400, muted, 1)
		}
		if ds[j] != nil && speedValid(ds[j]) {
			for typ := 0; typ < 2; typ++ {
				v := gross(ds[j].SpeedKeys, ds[j].Active)
				co := blue
				if typ == 1 {
					v = net(ds[j].SpeedKeys, ds[j].SpeedCorrections, ds[j].Active)
					co = green
				}
				dy := bottom - int(v/peak*float64(bottom-top))
				c.rect(xx-3, dy-3, 6, 6, 3, co, co)
			}
		}
		if j == 0 || ds[j] == nil || ds[j-1] == nil || !speedValid(ds[j]) || !speedValid(ds[j-1]) {
			continue
		}
		xp := left + (right-left)*(j-1)/(period-1)
		for _, typ := range []int{0, 1} {
			f := func(a *Day) float64 {
				if typ == 0 {
					return gross(a.SpeedKeys, a.Active)
				}
				return net(a.SpeedKeys, a.SpeedCorrections, a.Active)
			}
			co := blue
			if typ == 1 {
				co = green
			}
			c.line(xp, bottom-int(f(ds[j-1])/peak*float64(bottom-top)), xx, bottom-int(f(ds[j])/peak*float64(bottom-top)), 2, co)
		}
	}
	sy := y + h - 29
	c.button(36, sy, 30, 23, "‹", false, func() { setTrendOffset(trendOffset + 1) })
	c.button(c.w-164, sy, 30, 23, "›", false, func() { setTrendOffset(trendOffset - 1) })
	c.button(c.w-128, sy, 92, 23, tr("回到今天", "Today"), false, func() { setTrendOffset(0) })
	sl, sr := 76, c.w-176
	trendScroll = Rect{int32(c.p(sl)), int32(c.p(sy)), int32(c.p(sr)), int32(c.p(sy + 23))}
	c.rect(sl, sy+7, sr-sl, 9, 4, track, track)
	co := blue
	if currentLimit() == 0 {
		co = muted
	}
	c.rect(int(math.Round(float64(thumbLeft())/c.s)), sy+5, int(math.Round(float64(thumbWidth())/c.s)), 13, 6, co, co)
	yy := y + h + 12
	hh := c.h - yy - 20
	c.rect(20, yy, w, hh, 16, card, border)
	title := tr("10秒原始速度分布", "10 s gross speed distribution")
	if rhythmDistribution && !legacyView {
		title = tr("IKI 分布（直接輸入鍵間隔）", "IKI distribution (direct input pairs)")
	}
	c.text(38, yy+7, w-200, 26, title, 16, 650, fg, 0)
	if !legacyView {
		c.button(c.w-190, yy+8, 150, 25, tr("切換 WPM / IKI", "WPM / IKI"), rhythmDistribution, func() { rhythmDistribution = !rhythmDistribution })
	}
	counts := [5]int64{}
	var total int64
	names := []string{"< 40", "40–59", "60–79", "80–99", "100+"}
	unit := " WPM"
	if rhythmDistribution && !legacyView {
		names = []string{"<100", "100–199", "200–499", "500–999", "1000–5000"}
		unit = " ms"
		for j, v := range d.IKI {
			idx := 0
			if j >= 100 {
				idx = 4
			} else if j >= 50 {
				idx = 3
			} else if j >= 20 {
				idx = 2
			} else if j >= 10 {
				idx = 1
			}
			counts[idx] += v
			total += v
		}
	} else {
		for j, v := range d.Samples {
			idx := 0
			if j >= 100 {
				idx = 4
			} else if j >= 80 {
				idx = 3
			} else if j >= 60 {
				idx = 2
			} else if j >= 40 {
				idx = 1
			}
			counts[idx] += v
			total += v
		}
	}
	r := d.rhythm()
	detail := fmt.Sprintf("n=%d · %s", total, tr("完整10秒樣本；300+合併", "full 10 s blocks; 300+ pooled"))
	if legacyView {
		detail = sampleBasis()
	}
	if rhythmDistribution && !legacyView {
		detail = fmt.Sprintf("n=%d · %s %.0f ms · %s %.2f s · %.0f%%", r.Total, tr("中位", "Median"), r.MedianMS, tr("節奏上限", "Cutoff"), r.Cutoff, r.Retained*100)
	}
	c.text(38, yy+34, w-36, 22, detail, 12, 400, muted, 0)
	rh := max(18, (hh-64)/5)
	for j, n := range names {
		rY := yy + 60 + j*rh
		c.text(38, rY, 100, rh, n+unit, 12, 500, muted, 0)
		bw := w - 220
		p := 0.0
		if total > 0 {
			p = float64(counts[j]) / float64(total)
		}
		c.rect(140, rY+5, bw, max(5, rh-10), 4, track, track)
		if p > 0 {
			c.rect(140, rY+5, max(2, int(float64(bw)*p)), max(5, rh-10), 4, blue, blue)
		}
		c.text(c.w-100, rY, 63, rh, fmt.Sprintf("%.1f%%", p*100), 12, 500, fg, 2)
	}
}
func (c *Canvas) history() {
	c.text(20, 139, c.w-210, 35, tr("歷史紀錄 · ", "History · ")+datasetName(), 21, 650, fg, 0)
	c.button(c.w-148, 142, 128, 34, tr("匯出 CSV", "Export CSV"), true, exportCSV)
	w := c.w - 40
	y := 190
	h := c.h - y - 70
	c.rect(20, y, w, h, 16, card, border)
	head := []string{tr("日期", "Date"), "WPM", tr("淨 WPM", "Net WPM"), tr("退格/100鍵", "BS / 100 keys"), tr("按鍵", "Keys"), tr("有效時間", "Active time")}
	cw := (w - 28) / 6
	for j, s := range head {
		c.text(34+j*cw, y+8, cw, 32, s, 14, 600, muted, 1)
	}
	d := dates()
	rows := max(1, (h-48)/36)
	if offset >= len(d) {
		offset = 0
	}
	for j := 0; j < rows && offset+j < len(d); j++ {
		key := d[offset+j]
		x := viewStore().Days[key]
		yy := y + 44 + j*36
		c.line(34, yy, c.w-34, yy, 1, border)
		r := []string{key, val(gross(x.SpeedKeys, x.Active), speedValid(x)), val(net(x.SpeedKeys, x.SpeedCorrections, x.Active), speedValid(x)), val(correctionRate(x.Keys, x.Backspace+x.Repeat), x.Keys > 0 && correctionsAvailable()), fmt.Sprint(x.Keys), durationText(x.Active)}
		for a, v := range r {
			c.text(34+a*cw, yy, cw, 36, v, 14, 400, fg, 1)
		}
	}
	if len(d) == 0 {
		c.text(40, y+50, w-40, 60, tr("尚無紀錄", "No typing records yet"), 16, 500, muted, 1)
	}
	c.button(20, c.h-55, 100, 35, tr("上一頁", "Previous"), false, func() { offset = max(0, offset-rows) })
	c.button(128, c.h-55, 100, 35, tr("下一頁", "Next"), false, func() {
		if offset+rows < len(d) {
			offset += rows
		}
	})
	c.text(245, c.h-55, c.w-265, 35, fmt.Sprintf("%d / %d", min(offset+rows, len(d)), len(d)), 14, 500, muted, 2)
}
func (c *Canvas) settings() {
	c.text(20, 139, c.w-40, 35, tr("設定", "Settings"), 21, 650, fg, 0)
	w := c.w - 40
	c.rect(20, 185, w, 112, 16, card, border)
	c.text(40, 195, w-40, 32, tr("連續打字間隔門檻", "Typing interval threshold"), 17, 600, fg, 0)
	c.text(40, 230, w-275, 48, tr("僅影響日常速度及連續10秒樣本；IKI使用固定5秒上限。", "Daily/session windows only; IKI uses a fixed 5 s ceiling."), 14, 400, muted, 0)
	c.button(c.w-235, 233, 42, 36, "−", false, func() { tracker.reset(); store.Idle = math.Max(.5, store.Idle-.5); save() })
	c.text(c.w-188, 233, 90, 36, fmt.Sprintf("%.1f s", store.Idle), 18, 600, fg, 1)
	c.button(c.w-92, 233, 42, 36, "+", false, func() { tracker.reset(); store.Idle = math.Min(5, store.Idle+.5); save() })
	c.rect(20, 310, w, 95, 16, card, border)
	c.text(40, 317, w-40, 32, tr("語言與外觀", "Language and appearance"), 17, 600, fg, 0)
	c.button(40, 355, 150, 35, tr("English", "繁體中文"), false, func() { store.English = !store.English; save() })
	c.button(202, 355, 150, 35, tr("切換深淺色", "Toggle theme"), false, func() { store.Dark = !store.Dark; save() })
	c.rect(20, 418, w, 126, 16, card, border)
	c.text(40, 425, w-40, 33, tr("資料管理", "Data management"), 17, 600, fg, 0)
	c.button(40, 467, 150, 36, tr("開啟資料夾", "Open data folder"), false, func() { call(sh, "ShellExecuteW", hwnd, up("open"), up(folder), 0, 0, 1) })
	c.button(202, 467, 150, 36, tr("匯出 CSV", "Export CSV"), false, exportCSV)
	c.text(40, 510, w-40, 23, tr("v1.4.1 · 僅存每日聚合統計；舊版資料獨立保留", "v1.4.1 · Daily aggregates only; legacy data kept separately"), 12, 400, muted, 0)
	label := tr("隱藏速度小工具", "Hide speed widget")
	if store.WidgetHidden {
		label = tr("顯示速度小工具", "Show speed widget")
	}
	if !widgetFailed {
		c.button(364, 467, 180, 36, label, !store.WidgetHidden, func() { setWidgetVisible(store.WidgetHidden) })
	} else {
		c.text(364, 467, w-364, 36, tr("小工具無法啟動", "Widget unavailable"), 13, 500, muted, 0)
	}
	if saveErr != "" {
		c.text(20, 550, w, 30, tr("儲存失敗：", "Save failed: ")+saveErr, 13, 500, fg, 0)
	}
}
func paint(h uintptr) {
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
	bmp := call(g, "CreateCompatibleBitmap", dc, i(pw), i(ph))
	if mem == 0 || bmp == 0 {
		return
	}
	ob := call(g, "SelectObject", mem, bmp)
	defer func() { call(g, "SelectObject", mem, ob); call(g, "DeleteObject", bmp); call(g, "DeleteDC", mem) }()
	palette()
	b := call(g, "CreateSolidBrush", uintptr(bg))
	call(u, "FillRect", mem, ptr(&r), b)
	call(g, "DeleteObject", b)
	scale := float64(dpi) / 96
	c := Canvas{mem, scale, int(float64(pw) / scale), int(float64(ph) / scale), map[string]uintptr{}}
	hits = nil
	c.header()
	switch tab {
	case 0:
		c.overview()
	case 1:
		c.trends()
	case 2:
		c.history()
	case 3:
		c.settings()
	}
	call(g, "BitBlt", dc, 0, 0, i(pw), i(ph), mem, 0, 0, 0x00cc0020)
	for _, f := range c.fonts {
		call(g, "DeleteObject", f)
	}
}

func datasetName() string {
	if legacyView {
		return archiveName(selectedDataset())
	}
	return "v1.4"
}

func peakLabel() string {
	if legacyView {
		return tr("舊版峰值", "Legacy peak")
	}
	return tr("滑動10秒峰值", "Sliding 10 s peak")
}

func percentileText(d *Day, q float64) string {
	if d.sampleCount() == 0 {
		return "—"
	}
	v := d.quantile(q)
	_, _, _, cap := store.dataset(selectedDataset())
	if cap > 0 && v >= float64(cap) {
		return fmt.Sprintf("≥%d", cap)
	}
	return fmt.Sprintf("%.1f", v)
}

func selectedDataset() string {
	if !legacyView {
		return metricVersion
	}
	if archiveID != "" {
		return archiveID
	}
	return legacyModern
}
func archiveName(id string) string {
	switch id {
	case legacyModern:
		return "v1.2–1.3"
	case "legacy-v1.1":
		return "v1.1"
	case "legacy-v2-portable":
		return "Portable v2"
	case "legacy-v1.0-csv":
		return "v1.0 CSV"
	}
	return "v1.4"
}
func cycleDataset() {
	ids := []string{metricVersion}
	if len(store.LegacyDays) > 0 {
		ids = append(ids, legacyModern)
	}
	for _, id := range []string{"legacy-v2-portable", "legacy-v1.1", "legacy-v1.0-csv"} {
		if a := store.Archives[id]; a != nil && len(a.Days) > 0 {
			ids = append(ids, id)
		}
	}
	current := selectedDataset()
	next := 0
	for j, id := range ids {
		if id == current {
			next = (j + 1) % len(ids)
			break
		}
	}
	archiveID = ids[next]
	legacyView = archiveID != metricVersion
	offset = 0
	trendOffset = 0
}
func correctionsAvailable() bool { _, _, ok, _ := store.dataset(selectedDataset()); return ok }
func keyBasis() string {
	if legacyView {
		return tr("依原始版本計數", "Original-version key counts")
	}
	return tr("含 Enter；不含長按重複", "Enter included; repeats excluded")
}
func legacyDatasetCount() int {
	n := len(store.Archives)
	if len(store.LegacyDays) > 0 {
		n++
	}
	return n
}
func legacyRecordCount() int {
	n := len(store.LegacyDays)
	for _, a := range store.Archives {
		n += len(a.Days)
	}
	return n
}
func windowTitle() string {
	if isolated {
		return "WPM Monitor v1.4.1 [Isolated test data]"
	}
	return "WPM Monitor v1.4.1"
}
func startupError(err error) {
	if importOnly {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	call(u, "MessageBoxW", 0, up(err.Error()), up("WPM Monitor — Data error"), 0x10)
}
