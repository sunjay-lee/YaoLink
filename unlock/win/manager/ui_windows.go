//go:build windows

package manager

import (
	"errors"
	"fmt"
	"time"

	"unsafe"

	"golang.org/x/sys/windows"
)

// The UI runs on one locked OS thread. Only change runs in a worker. No PIN
// or QR text is copied into a control, the clipboard or a browser.
const (
	windowTitle  = "YaoLink · 配对手机"
	canvasWidth  = 404
	canvasHeight = 574
	bg           = 0x111613
	card         = 0x1c241f
	edge         = 0x324039
	surface      = 0x29362f
	accent       = 0xc5fa80
	ink          = 0x152314
	fg           = 0xf3f6f4
	muted        = 0xa9bbb0
	amber        = 0xffcf86
	red          = 0xffaca4
	center       = 1
	right        = 2
)

const (
	normal = iota
	small
	bold
	title
	brand
	mono
)

var (
	uiUser  = windows.NewLazySystemDLL("user32.dll")
	uiGDI   = windows.NewLazySystemDLL("gdi32.dll")
	uiProcs = make(map[string]*windows.LazyProc)
)

//go:uintptrescapes
func ucall(name string, args ...uintptr) uintptr {
	f := uiProcs[name]
	if f == nil {
		f = uiUser.NewProc(name)
		uiProcs[name] = f
	}
	v, _, _ := f.Call(args...)
	return v
}

//go:uintptrescapes
func gcall(name string, args ...uintptr) uintptr {
	f := uiProcs[name]
	if f == nil {
		f = uiGDI.NewProc(name)
		uiProcs[name] = f
	}
	v, _, _ := f.Call(args...)
	return v
}

func uiText(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func uiColor(rgb int) uintptr { return uintptr((rgb&255)<<16 | (rgb & 0xff00) | (rgb>>16)&255) }

type uiClass struct {
	Size, Style                   uint32
	Proc                          uintptr
	ClassExtra, WindowExtra       int32
	Instance, Icon, Cursor, Brush uintptr
	Menu, Class                   *uint16
	SmallIcon                     uintptr
}

type uiMessage struct {
	Hwnd    uintptr
	Code    uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type setupUI struct {
	expires                  time.Time
	hwnd, instance           uintptr
	fonts                    [mono + 1]uintptr
	dpi                      int
	state                    viewState
	protected, active, ready bool
}

func (a *setupUI) px(n int) uintptr { return uintptr((n*a.dpi + 48) / 96) }

func (a *setupUI) initFonts() error {
	for key, spec := range map[int][2]int{
		normal: {16, 400}, small: {14, 400}, bold: {16, 600},
		title: {21, 600}, brand: {27, 700}, mono: {23, 600},
	} {
		face := "Microsoft YaHei UI"
		if key == mono {
			face = "Consolas"
		}
		a.fonts[key] = gcall("CreateFontW", -a.px(spec[0]), 0, 0, 0, uintptr(spec[1]), 0, 0, 0,
			1, 0, 0, 5, 0, uintptr(unsafe.Pointer(uiText(face))))
		if a.fonts[key] == 0 {
			return errors.New("无法创建 Windows 字体")
		}
	}
	return nil
}

func (a *setupUI) clearFonts() {
	for i, f := range a.fonts {
		if f != 0 {
			gcall("DeleteObject", f)
			a.fonts[i] = 0
		}
	}
}

type uiCanvas struct {
	*setupUI
	dc uintptr
}

func (p uiCanvas) box(x, y, w, h, rgb, r int) {
	// DC_BRUSH and NULL_PEN are stock GDI objects.
	oldBrush := gcall("SelectObject", p.dc, gcall("GetStockObject", 18))
	oldPen := gcall("SelectObject", p.dc, gcall("GetStockObject", 8))
	gcall("SetDCBrushColor", p.dc, uiColor(rgb))
	if r == 0 {
		gcall("Rectangle", p.dc, p.px(x), p.px(y), p.px(x+w), p.px(y+h))
	} else {
		gcall("RoundRect", p.dc, p.px(x), p.px(y), p.px(x+w), p.px(y+h), p.px(2*r), p.px(2*r))
	}
	gcall("SelectObject", p.dc, oldBrush)
	gcall("SelectObject", p.dc, oldPen)
}

func (p uiCanvas) text(x, y, w, h, font, rgb int, align uintptr, s string) {
	if s == "" {
		return
	}
	r := windows.Rect{Left: int32(p.px(x)), Top: int32(p.px(y)), Right: int32(p.px(x + w)), Bottom: int32(p.px(y + h))}
	old := gcall("SelectObject", p.dc, p.fonts[font])
	gcall("SetBkMode", p.dc, 1)
	gcall("SetTextColor", p.dc, uiColor(rgb))
	const single = 0x20 | 0x04 | 0x8000 // DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS
	flags := align | 0x800              // DT_NOPREFIX
	if h >= 48 && font == normal {
		flags |= 0x10 | 0x8000
	} else {
		flags |= single
	}
	ucall("DrawTextW", p.dc, uintptr(unsafe.Pointer(uiText(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	gcall("SelectObject", p.dc, old)
}

func (p uiCanvas) lock(x, y int) {
	p.box(x, y, 46, 46, accent, 14)
	p.box(x+14, y+8, 18, 23, ink, 9)
	p.box(x+17, y+11, 12, 18, accent, 6)
	p.box(x+10, y+20, 26, 18, ink, 5)
	p.box(x+21, y+25, 4, 8, accent, 2)
}

// Draw contiguous runs directly into the native back buffer. The QR matrix
// already includes its quiet zone. Never stretch it using fractional pixels.
func (p uiCanvas) qr(x, y, size int, matrix [][]bool) {
	if len(matrix) == 0 {
		return
	}
	side := int(p.px(size))
	step := side / len(matrix)
	if step == 0 {
		return
	}
	for _, row := range matrix {
		if len(row) != len(matrix) {
			return
		}
	}
	left := int(p.px(x)) + (side-step*len(matrix))/2
	top := int(p.px(y)) + (side-step*len(matrix))/2
	gcall("PatBlt", p.dc, p.px(x), p.px(y), uintptr(side), uintptr(side), 0x00ff0062) // WHITENESS
	for y, row := range matrix {
		for x := 0; x < len(row); {
			if !row[x] {
				x++
				continue
			}
			start := x
			for x < len(row) && row[x] {
				x++
			}
			gcall("PatBlt", p.dc, uintptr(left+step*start), uintptr(top+step*y), uintptr(step*(x-start)), uintptr(step), 0x00000042) // BLACKNESS
		}
	}
}

// The only custom privileged surface displays the one-use QR. Never pass
// its pixels, private invitation or account verifier to the browser.
func (p uiCanvas) render() {
	s := p.state
	p.box(0, 0, canvasWidth, canvasHeight, bg, 0)
	p.lock(25, 24)
	p.text(86, 20, 300, 30, title, fg, 0, "配对手机")
	p.text(86, 50, 302, 24, small, muted, 0, s.Account)
	p.box(24, 90, 356, 346, card, 18)
	if p.protected && p.active && s.Installed && s.Running && !s.Paired && len(s.QR) > 0 && s.Seconds > 0 {
		p.qr(58, 107, 288, s.QR)
		p.text(34, 400, 336, 24, small, accent, center, fmt.Sprintf("请在 %d 分 %02d 秒内扫码", s.Seconds/60, s.Seconds%60))
	} else {
		titleText, help := "配对码已隐藏", "回到此窗口可继续扫码"
		if !p.protected {
			titleText, help = "系统无法保护配对码", "请关闭此窗口并在本机桌面重试"
		} else if s.Paired {
			titleText, help = "扫码成功", "请在手机上验证指纹"
		} else if s.Seconds <= 0 || len(s.QR) == 0 {
			titleText, help = "配对码不可用", "请重新打开配对窗口"
		}
		p.text(34, 216, 336, 36, title, fg, center, titleText)
		p.text(34, 261, 336, 34, normal, muted, center, help)
	}
	p.text(24, 451, 356, 25, small, muted, center, "请核对手机上显示的电脑校验码")
	p.text(24, 479, 356, 32, mono, fg, center, s.Pin)
	if !s.Paired {
		p.text(24, 528, 356, 26, small, muted, center, "请用手机上的 YaoLink 扫码")
	}
}
func (a *setupUI) paint(hwnd uintptr) {
	var ps struct {
		DC              uintptr
		Erase           int32
		Bounds          windows.Rect
		Restore, Update int32
		Reserved        [32]byte
	}
	dc := ucall("BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	defer ucall("EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 || !a.ready {
		return
	}
	w, h := a.px(canvasWidth), a.px(canvasHeight)
	mem := gcall("CreateCompatibleDC", dc)
	bmp := gcall("CreateCompatibleBitmap", dc, w, h)
	if mem != 0 {
		defer gcall("DeleteDC", mem)
	}
	if bmp != 0 {
		defer gcall("DeleteObject", bmp)
	}
	if mem == 0 || bmp == 0 {
		uiCanvas{a, dc}.render()
		return
	}
	old := gcall("SelectObject", mem, bmp)
	uiCanvas{a, mem}.render()
	gcall("BitBlt", dc, 0, 0, w, h, mem, 0, 0, 0x00cc0020)
	gcall("SelectObject", mem, old)
}

func (a *setupUI) handle(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x0f:
		a.paint(hwnd)
		return 0
	case 0x14:
		return 1
	case 0x1c:
		a.active = w != 0
		ucall("InvalidateRect", hwnd, 0, 0)
		ucall("UpdateWindow", hwnd)
	case 0x113:
		if a.ready && w == 1 {
			next := snapshot()
			if next.Paired != a.state.Paired || next.Rehearsed {
				publishPairing(next)
			}
			if !a.state.Paired && next.Paired {
				a.expires = time.Now().Add(5 * time.Minute)
			}
			if pairingWindowClosed(a.state, next, time.Now().After(a.expires)) {
				ucall("DestroyWindow", hwnd)
				return 0
			}
			a.state = next
			ucall("InvalidateRect", hwnd, 0, 0)
		}
		return 0
	case 0x100:
		if w == 27 {
			ucall("DestroyWindow", hwnd)
			return 0
		}
	case 2:
		a.ready = false
		ucall("KillTimer", hwnd, 1)
		ucall("PostQuitMessage", 0)
		return 0
	}
	return ucall("DefWindowProcW", hwnd, uintptr(msg), w, l)
}

func showPairing(v viewState) error {
	ucall("SetProcessDPIAware")
	a := &setupUI{active: true}
	dc := ucall("GetDC", 0)
	a.dpi = int(gcall("GetDeviceCaps", dc, 88))
	ucall("ReleaseDC", 0, dc)
	if a.dpi == 0 {
		a.dpi = 96
	}
	var work windows.Rect
	if ucall("SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&work)), 0) == 0 {
		work.Right = int32(ucall("GetSystemMetrics", 0))
		work.Bottom = int32(ucall("GetSystemMetrics", 1))
	}
	width, height := int(work.Right-work.Left), int(work.Bottom-work.Top)
	const style = 0x00c80000 // caption and close control
	var frame windows.Rect
	for {
		frame = windows.Rect{Right: int32(a.px(canvasWidth)), Bottom: int32(a.px(canvasHeight))}
		ucall("AdjustWindowRectEx", uintptr(unsafe.Pointer(&frame)), style, 0, 0)
		if a.dpi <= 72 || int(frame.Right-frame.Left) <= width && int(frame.Bottom-frame.Top) <= height {
			break
		}
		a.dpi -= 2
	}
	ww, wh := int(frame.Right-frame.Left), int(frame.Bottom-frame.Top)
	x, y := int(work.Left)+(width-ww)/2, int(work.Top)+(height-wh)/2
	defer a.clearFonts()
	if err := a.initFonts(); err != nil {
		return err
	}
	a.instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cls := uiClass{Instance: a.instance, Proc: windows.NewCallback(a.handle), Class: uiText("YaoLinkPairingSheet"),
		Icon: ucall("LoadIconW", a.instance, 1), Cursor: ucall("LoadCursorW", 0, 32512)}
	if cls.Icon == 0 {
		cls.Icon = ucall("LoadIconW", 0, 32512)
	}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if ucall("RegisterClassExW", uintptr(unsafe.Pointer(&cls))) == 0 {
		return errors.New("无法注册配对窗口")
	}
	a.hwnd = ucall("CreateWindowExW", 0, uintptr(unsafe.Pointer(cls.Class)), uintptr(unsafe.Pointer(uiText(windowTitle))),
		style, uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, a.instance, 0)
	if a.hwnd == 0 {
		return errors.New("无法创建配对窗口")
	}
	defer func() {
		if ucall("IsWindow", a.hwnd) != 0 {
			ucall("DestroyWindow", a.hwnd)
		}
	}()
	// WDA_EXCLUDEFROMCAPTURE, falling back to WDA_MONITOR. This limits
	// capture via supported Windows APIs, not cameras or privileged software.
	a.protected = ucall("SetWindowDisplayAffinity", a.hwnd, 0x11) != 0 || ucall("SetWindowDisplayAffinity", a.hwnd, 1) != 0
	dark := uint32(1)
	dwm := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if dwm.Find() == nil {
		dwm.Call(a.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	}
	a.ready = true
	a.state = v
	a.expires = time.Now().Add(5 * time.Minute)
	if ucall("SetTimer", a.hwnd, 1, 1000, 0) == 0 {
		return errors.New("无法自动刷新解锁状态")
	}
	ucall("ShowWindow", a.hwnd, 5)
	ucall("UpdateWindow", a.hwnd)
	var m uiMessage
	for {
		ret := int32(ucall("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if ret == 0 {
			return nil
		}
		if ret < 0 {
			return errors.New("读取 Windows 窗口消息失败")
		}
		ucall("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		ucall("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
