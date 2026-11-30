//go:build windows

package win32

import (
	"syscall"
	"unsafe"
)

// Drawing of owner-drawn controls (the drop-down lists with check boxes)
// and the popup windows they open.

var (
	uxtheme = syscall.NewLazyDLL("uxtheme.dll")

	procFillRect            = user32.NewProc("FillRect")
	procDrawEdge            = user32.NewProc("DrawEdge")
	procDrawFrameControl    = user32.NewProc("DrawFrameControl")
	procDrawFocusRect       = user32.NewProc("DrawFocusRect")
	procClientToScreen      = user32.NewProc("ClientToScreen")
	procIsWindowEnabled     = user32.NewProc("IsWindowEnabled")
	procGetTickCount        = kernel32.NewProc("GetTickCount")
	procGetTextExtentPoint  = gdi32.NewProc("GetTextExtentPoint32W")
	procOpenThemeData       = uxtheme.NewProc("OpenThemeData")
	procCloseThemeData      = uxtheme.NewProc("CloseThemeData")
	procDrawThemeBackground = uxtheme.NewProc("DrawThemeBackground")
)

// Messages, styles and flags of owner drawing and popups.
const (
	WM_DRAWITEM       = 0x002B
	WM_ACTIVATE       = 0x0006
	WM_KEYDOWN        = 0x0100
	WA_INACTIVE       = 0
	BS_OWNERDRAW      = 0x000B
	BS_LEFT           = 0x0100
	WS_EX_TOOLWINDOW  = 0x00000080
	WS_EX_TOPMOST     = 0x00000008
	ODS_SELECTED      = 0x0001
	ODS_DISABLED      = 0x0004
	ODS_FOCUS         = 0x0010
	VK_ESCAPE         = 0x1B
	SW_SHOWNOACTIVATE = 4

	dtLeft, dtVCenter, dtSingleLine, dtEndEllipsis, dtNoPrefix = 0x0, 0x4, 0x20, 0x8000, 0x800
	edgeSunken, bfRect                                         = 0x000A, 0x000F
	dfcScroll, dfcsScrollCombobox, dfcsInactive, dfcsPushed    = 3, 0x0005, 0x0100, 0x0200

	cpReadonly, cpDropDownButtonRight = 5, 6 // parts of the COMBOBOX theme class
)

// DRAWITEMSTRUCT is sent with WM_DRAWITEM.
type DRAWITEMSTRUCT struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	HwndItem   uintptr
	HDC        uintptr
	RcItem     RECT
	ItemData   uintptr
}

// FillRect paints r with a brush.
func FillRect(hdc uintptr, r *RECT, brush uintptr) {
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(r)), brush)
}

// DrawText draws one line of text in r, vertically centred, with "..." when it is too long.
func DrawText(hdc uintptr, text string, r *RECT) {
	u, _ := syscall.UTF16FromString(text)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(r)),
		dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
}

// TextWidth is the width of one line of text drawn with font.
func TextWidth(font uintptr, text string) int32 {
	dc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, dc)
	old, _, _ := procSelectObject.Call(dc, font)
	defer procSelectObject.Call(dc, old)
	u, _ := syscall.UTF16FromString(text)
	var size struct{ CX, CY int32 }
	procGetTextExtentPoint.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&size)))
	return size.CX
}

// SelectFont selects a font into a device context and returns the previous one.
func SelectFont(hdc, font uintptr) uintptr {
	old, _, _ := procSelectObject.Call(hdc, font)
	return old
}

// DrawComboBox draws a read-only drop-down list (the box and its arrow) in
// r as Windows draws its own: themed when the theme is on, classic
// otherwise. It returns the rectangle left for the text.
func DrawComboBox(hwnd, hdc uintptr, r RECT, pressed, disabled bool) RECT {
	arrowW := int32(GetSystemMetrics(2 /*SM_CXVSCROLL*/))
	arrow := RECT{Left: r.Right - arrowW - 1, Top: r.Top + 1, Right: r.Right - 1, Bottom: r.Bottom - 1}
	text := RECT{Left: r.Left + 6, Top: r.Top + 1, Right: arrow.Left - 2, Bottom: r.Bottom - 1}
	theme, _, _ := procOpenThemeData.Call(hwnd, uintptr(unsafe.Pointer(Str("COMBOBOX"))))
	if theme != 0 {
		defer procCloseThemeData.Call(theme)
		state := uintptr(1) // normal
		switch {
		case disabled:
			state = 4
		case pressed:
			state = 3
		}
		hr, _, _ := procDrawThemeBackground.Call(theme, hdc, cpReadonly, state, uintptr(unsafe.Pointer(&r)), 0)
		if hr == 0 {
			procDrawThemeBackground.Call(theme, hdc, cpDropDownButtonRight, state, uintptr(unsafe.Pointer(&arrow)), 0)
			return text
		}
	}
	FillRect(hdc, &r, GetSysColorBrush(COLOR_WINDOW))
	procDrawEdge.Call(hdc, uintptr(unsafe.Pointer(&r)), edgeSunken, bfRect)
	arrow = RECT{Left: r.Right - arrowW - 2, Top: r.Top + 2, Right: r.Right - 2, Bottom: r.Bottom - 2}
	flags := uintptr(dfcsScrollCombobox)
	if disabled {
		flags |= dfcsInactive
	}
	if pressed {
		flags |= dfcsPushed
	}
	procDrawFrameControl.Call(hdc, uintptr(unsafe.Pointer(&arrow)), dfcScroll, flags)
	return text
}

// DrawFocusRect draws the dotted rectangle of the keyboard focus.
func DrawFocusRect(hdc uintptr, r *RECT) { procDrawFocusRect.Call(hdc, uintptr(unsafe.Pointer(r))) }

// ClientToScreen converts a point of a window to screen coordinates.
func ClientToScreen(hwnd uintptr, p *POINT) {
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

// IsWindowEnabled tells whether a window accepts input.
func IsWindowEnabled(hwnd uintptr) bool {
	r, _, _ := procIsWindowEnabled.Call(hwnd)
	return r != 0
}

// TickCount is the number of milliseconds since Windows started.
func TickCount() uint32 {
	r, _, _ := procGetTickCount.Call()
	return uint32(r)
}
