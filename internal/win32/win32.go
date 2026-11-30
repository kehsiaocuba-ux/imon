//go:build windows

// Package win32 is the small part of the Windows API the imon app uses,
// called directly through the standard syscall package (no cgo, no
// third-party modules), so the app cross-compiles from any OS.
package win32

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procAppendMenuW          = user32.NewProc("AppendMenuW")
	procCheckMenuItem        = user32.NewProc("CheckMenuItem")
	procDrawTextW            = user32.NewProc("DrawTextW")
	procCreateMenu           = user32.NewProc("CreateMenu")
	procCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procFindWindowW          = user32.NewProc("FindWindowW")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procGetDC                = user32.NewProc("GetDC")
	procGetFocus             = user32.NewProc("GetFocus")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procGetSysColor          = user32.NewProc("GetSysColor")
	procGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
	procIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	procIsIconic             = user32.NewProc("IsIconic")
	procLoadCursorW          = user32.NewProc("LoadCursorW")
	procLoadImageW           = user32.NewProc("LoadImageW")
	procMessageBoxW          = user32.NewProc("MessageBoxW")
	procMoveWindow           = user32.NewProc("MoveWindow")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procRedrawWindow         = user32.NewProc("RedrawWindow")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procSetFocus             = user32.NewProc("SetFocus")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procSetMenu              = user32.NewProc("SetMenu")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procShowWindow           = user32.NewProc("ShowWindow")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procUpdateWindow         = user32.NewProc("UpdateWindow")

	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procGetDeviceCaps    = gdi32.NewProc("GetDeviceCaps")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSelectObject     = gdi32.NewProc("SelectObject")

	procCreateMutexW     = kernel32.NewProc("CreateMutexW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	procShellExecuteW        = shell32.NewProc("ShellExecuteW")
)

// Window styles and messages.
const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_POPUP            = 0x80000000
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_TABSTOP          = 0x00010000
	WS_GROUP            = 0x00020000
	WS_BORDER           = 0x00800000
	WS_VSCROLL          = 0x00200000
	WS_CLIPCHILDREN     = 0x02000000
	WS_CLIPSIBLINGS     = 0x04000000

	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_CONTROLPARENT = 0x00010000
	WS_EX_DLGMODALFRAME = 0x00000001

	ES_AUTOHSCROLL       = 0x0080
	ES_MULTILINE         = 0x0004
	ES_AUTOVSCROLL       = 0x0040
	ES_READONLY          = 0x0800
	WS_HSCROLL           = 0x00100000
	LBS_NOTIFY           = 0x0001
	LBS_NOINTEGRALHEIGHT = 0x0100
	BS_AUTOCHECKBOX      = 0x0003
	BM_GETCHECK          = 0x00F0
	BM_SETCHECK          = 0x00F1
	LB_RESETCONTENT      = 0x0184
	LB_ADDSTRING         = 0x0180
	LB_SETCURSEL         = 0x0186
	LB_GETCURSEL         = 0x0188
	LBN_SELCHANGE        = 1
	EM_SETSEL            = 0x00B1
	WM_COPY              = 0x0301
	WM_HELP              = 0x0053
	WM_CTLCOLOREDIT      = 0x0133
	BS_PUSHBUTTON        = 0x0000
	BS_DEFPUSHBUTTON     = 0x0001
	SS_LEFT              = 0x0000
	SS_NOPREFIX          = 0x0080
	SS_RIGHT             = 0x0002
	SS_CENTERIMAGE       = 0x0200
	SS_ENDELLIPSIS       = 0x4000
	CBS_DROPDOWNLIST     = 0x0003

	WM_CREATE         = 0x0001
	WM_DESTROY        = 0x0002
	WM_SIZE           = 0x0005
	WM_CLOSE          = 0x0010
	WM_GETMINMAXINFO  = 0x0024
	WM_SETFONT        = 0x0030
	WM_SETICON        = 0x0080
	WM_NOTIFY         = 0x004E
	WM_COMMAND        = 0x0111
	WM_CTLCOLORSTATIC = 0x0138
	WM_USER           = 0x0400
	WM_APP            = 0x8000

	BN_CLICKED         = 0
	CBN_SELCHANGE      = 1
	CBN_KILLFOCUS      = 4
	CB_ADDSTRING       = 0x0143
	CB_GETCURSEL       = 0x0147
	CB_SETCURSEL       = 0x014E
	CB_RESETCONTENT    = 0x014B
	CB_GETCOUNT        = 0x0146
	CB_SETDROPPEDWIDTH = 0x0160
	EM_SETCUEBANNER    = 0x1501

	IDOK     = 1
	IDCANCEL = 2
	IDYES    = 6

	SW_HIDE       = 0
	SW_SHOWNORMAL = 1
	SW_SHOW       = 5
	SW_RESTORE    = 9

	CW_USEDEFAULT = ^uintptr(0x7FFFFFFF) // 0x80000000 as an int

	COLOR_WINDOW     = 5
	COLOR_BTNFACE    = 15
	COLOR_WINDOWTEXT = 8

	IDC_ARROW   = 32512
	IMAGE_ICON  = 1
	ICON_SMALL  = 0
	ICON_BIG    = 1
	LOGPIXELSX  = 88
	TRANSPARENT = 1
	SM_CXSCREEN = 0
	SM_CYSCREEN = 1

	MB_OK           = 0x00
	MB_YESNO        = 0x04
	MB_ICONERROR    = 0x10
	MB_ICONQUESTION = 0x20
	MB_ICONWARNING  = 0x30
	MB_ICONINFO     = 0x40

	MF_STRING    = 0x0000
	MF_POPUP     = 0x0010
	MF_SEPARATOR = 0x0800
	MF_CHECKED   = 0x0008
	MF_UNCHECKED = 0x0000

	ERROR_ALREADY_EXISTS = 183
)

// Common controls.
const (
	ICC_LISTVIEW_CLASSES = 0x0001
	ICC_BAR_CLASSES      = 0x0004
	ICC_TAB_CLASSES      = 0x0008
	ICC_STANDARD_CLASSES = 0x4000
	ICC_UPDOWN_CLASS     = 0x0010
	ICC_DATE_CLASSES     = 0x0100

	ES_NUMBER    = 0x2000
	ES_PASSWORD  = 0x0020
	EN_CHANGE    = 0x0300
	EN_KILLFOCUS = 0x0200

	UDS_SETBUDDYINT = 0x0002
	UDS_ALIGNRIGHT  = 0x0004
	UDS_ARROWKEYS   = 0x0020
	UDS_NOTHOUSANDS = 0x0080
	UDM_SETBUDDY    = WM_USER + 105
	UDM_SETRANGE32  = WM_USER + 111
	UDM_SETPOS32    = WM_USER + 113

	DTM_GETSYSTEMTIME  = 0x1001
	DTM_SETSYSTEMTIME  = 0x1002
	DTM_SETFORMATW     = 0x1032
	DTN_DATETIMECHANGE = -759
	GDT_VALID          = 0

	LVS_REPORT           = 0x0001
	LVS_SINGLESEL        = 0x0004
	LVS_SHOWSELALWAYS    = 0x0008
	LVS_OWNERDATA        = 0x1000
	LVS_NOSORTHEADER     = 0x8000
	LVS_EX_GRIDLINES     = 0x0001
	LVS_EX_FULLROWSELECT = 0x0020
	LVS_EX_DOUBLEBUFFER  = 0x00010000

	LVM_FIRST                    = 0x1000
	LVM_GETITEMCOUNT             = LVM_FIRST + 4
	LVM_GETNEXTITEM              = LVM_FIRST + 12
	LVM_ENSUREVISIBLE            = LVM_FIRST + 19
	LVM_SETCOLUMNWIDTH           = LVM_FIRST + 30
	LVM_SETITEMSTATE             = LVM_FIRST + 43
	LVM_SETITEMCOUNT             = LVM_FIRST + 47
	LVM_SETEXTENDEDLISTVIEWSTYLE = LVM_FIRST + 54
	LVM_INSERTCOLUMNW            = LVM_FIRST + 97
	LVNI_SELECTED                = 0x0002
	LVSICF_NOINVALIDATEALL       = 0x1
	LVSICF_NOSCROLL              = 0x2
	LVSCW_AUTOSIZE_USEHEADER     = -2
	LVCF_FMT                     = 0x1
	LVCF_WIDTH                   = 0x2
	LVCF_TEXT                    = 0x4
	LVCF_SUBITEM                 = 0x8
	LVCFMT_LEFT                  = 0
	LVCFMT_RIGHT                 = 1
	LVIF_TEXT                    = 0x1
	LVIS_SELECTED                = 0x2
	LVIS_FOCUSED                 = 0x1

	LVN_ITEMCHANGED  = -101
	LVN_GETDISPINFOW = -177
	NM_DBLCLK        = -3
	NM_CUSTOMDRAW    = -12

	CDDS_PREPAINT          = 0x00001
	CDDS_ITEMPREPAINT      = 0x10001
	CDDS_SUBITEM           = 0x20000
	CDRF_DODEFAULT         = 0x00
	CDRF_NOTIFYITEMDRAW    = 0x20
	CDRF_NOTIFYSUBITEMDRAW = 0x20

	TCM_FIRST       = 0x1300
	TCM_GETCURSEL   = TCM_FIRST + 11
	TCM_SETCURSEL   = TCM_FIRST + 12
	TCM_ADJUSTRECT  = TCM_FIRST + 40
	TCM_INSERTITEMW = TCM_FIRST + 62
	TCIF_TEXT       = 0x1
	TCN_SELCHANGE   = -551

	SB_SETPARTS    = WM_USER + 4
	SB_SETTEXTW    = WM_USER + 11
	SBARS_SIZEGRIP = 0x0100

	OFN_OVERWRITEPROMPT = 0x00000002
	OFN_NOCHANGEDIR     = 0x00000008
	OFN_PATHMUSTEXIST   = 0x00000800
)

// POINT, RECT, MSG and the other structures mirror the Windows SDK layouts.
type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	Private uint32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type NMHDR struct {
	HwndFrom uintptr
	IDFrom   uintptr
	Code     uint32
}

type LVCOLUMNW struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	PszText    *uint16
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
}

type LVITEMW struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	State      uint32
	StateMask  uint32
	PszText    *uint16
	CchTextMax int32
	IImage     int32
	LParam     uintptr
	IIndent    int32
	IGroupID   int32
	CColumns   uint32
	PuColumns  *uint32
	PiColFmt   *int32
	IGroup     int32
}

type NMLVDISPINFOW struct {
	Hdr  NMHDR
	Item LVITEMW
}

type NMCUSTOMDRAW struct {
	Hdr        NMHDR
	DrawStage  uint32
	Hdc        uintptr
	Rc         RECT
	ItemSpec   uintptr
	ItemState  uint32
	ItemlParam uintptr
}

type NMLVCUSTOMDRAW struct {
	Nmcd      NMCUSTOMDRAW
	ClrText   uint32
	ClrTextBk uint32
	ISubItem  int32
}

type TCITEMW struct {
	Mask        uint32
	DwState     uint32
	DwStateMask uint32
	PszText     *uint16
	CchTextMax  int32
	IImage      int32
	LParam      uintptr
}

type MINMAXINFO struct {
	PtReserved     POINT
	PtMaxSize      POINT
	PtMaxPosition  POINT
	PtMinTrackSize POINT
	PtMaxTrackSize POINT
}

type OPENFILENAMEW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        uintptr
	DwReserved        uint32
	FlagsEx           uint32
}

// SYSTEMTIME is a calendar date and time (used by the date-time pickers).
type SYSTEMTIME struct {
	Year, Month, DayOfWeek, Day, Hour, Minute, Second, Milliseconds uint16
}

type initCommonControlsEx struct {
	Size uint32
	ICC  uint32
}

// Str converts s to a NUL-terminated UTF-16 string.
func Str(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil { // s contains a NUL: drop everything after it
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// Ptr reinterprets a message parameter as a pointer (lParam of WM_NOTIFY...).
func Ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

// RGB builds a COLORREF.
func RGB(r, g, b byte) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

// LoWord / HiWord split a message parameter.
func LoWord(v uintptr) uint32 { return uint32(v) & 0xFFFF }
func HiWord(v uintptr) uint32 { return (uint32(v) >> 16) & 0xFFFF }

func InitCommonControls() {
	icc := initCommonControlsEx{Size: 8, ICC: ICC_LISTVIEW_CLASSES | ICC_BAR_CLASSES | ICC_TAB_CLASSES | ICC_STANDARD_CLASSES |
		ICC_UPDOWN_CLASS | ICC_DATE_CLASSES}
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
}

func GetModuleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

func RegisterClassEx(wc *WNDCLASSEXW) uint16 {
	wc.CbSize = uint32(unsafe.Sizeof(*wc))
	r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	return uint16(r)
}

func CreateWindowEx(exStyle uint32, class, title string, style uint32, x, y, w, h int32, parent, menu, instance uintptr) uintptr {
	hwnd, _, _ := procCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(Str(class))), uintptr(unsafe.Pointer(Str(title))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, menu, instance, 0)
	return hwnd
}

func DefWindowProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), w, l)
	return r
}

func SendMessage(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(hwnd, uintptr(msg), w, l)
	return r
}

func PostMessage(hwnd uintptr, msg uint32, w, l uintptr) bool {
	r, _, _ := procPostMessageW.Call(hwnd, uintptr(msg), w, l)
	return r != 0
}

// GetMessage returns false on WM_QUIT (or error).
func GetMessage(m *MSG) bool {
	r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(m)), 0, 0, 0)
	return int32(r) > 0
}

func TranslateMessage(m *MSG) { procTranslateMessage.Call(uintptr(unsafe.Pointer(m))) }
func DispatchMessage(m *MSG)  { procDispatchMessageW.Call(uintptr(unsafe.Pointer(m))) }

func IsDialogMessage(hwnd uintptr, m *MSG) bool {
	r, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(m)))
	return r != 0
}

func PostQuitMessage(code int) { procPostQuitMessage.Call(uintptr(code)) }

func DestroyWindow(hwnd uintptr) { procDestroyWindow.Call(hwnd) }

func ShowWindow(hwnd uintptr, cmd int) { procShowWindow.Call(hwnd, uintptr(cmd)) }

func UpdateWindow(hwnd uintptr) { procUpdateWindow.Call(hwnd) }

func MoveWindow(hwnd uintptr, x, y, w, h int32) {
	procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

func EnableWindow(hwnd uintptr, enable bool) {
	v := uintptr(0)
	if enable {
		v = 1
	}
	procEnableWindow.Call(hwnd, v)
}

func SetFocus(hwnd uintptr) { procSetFocus.Call(hwnd) }

func GetFocus() uintptr {
	r, _, _ := procGetFocus.Call()
	return r
}

func SetForegroundWindow(hwnd uintptr) { procSetForegroundWindow.Call(hwnd) }

func IsIconic(hwnd uintptr) bool {
	r, _, _ := procIsIconic.Call(hwnd)
	return r != 0
}

func FindWindow(class string) uintptr {
	r, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(Str(class))), 0)
	return r
}

func GetClientRect(hwnd uintptr) RECT {
	var r RECT
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func GetWindowRect(hwnd uintptr) RECT {
	var r RECT
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func SetWindowText(hwnd uintptr, text string) {
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(Str(text))))
}

func GetWindowText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func InvalidateRect(hwnd uintptr, erase bool) {
	e := uintptr(0)
	if erase {
		e = 1
	}
	procInvalidateRect.Call(hwnd, 0, e)
}

func LoadCursor(id uintptr) uintptr {
	r, _, _ := procLoadCursorW.Call(0, id)
	return r
}

// LoadIcon loads icon resource id from the executable at the given size (0 if absent).
func LoadIcon(instance uintptr, id, size int) uintptr {
	r, _, _ := procLoadImageW.Call(instance, uintptr(id), IMAGE_ICON, uintptr(size), uintptr(size), 0)
	return r
}

func GetSysColorBrush(index int) uintptr {
	r, _, _ := procGetSysColorBrush.Call(uintptr(index))
	return r
}

func GetSysColor(index int) uint32 {
	r, _, _ := procGetSysColor.Call(uintptr(index))
	return uint32(r)
}

func GetSystemMetrics(index int) int32 {
	r, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int32(r)
}

func MessageBox(hwnd uintptr, text, caption string, flags uint32) int {
	r, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(Str(text))), uintptr(unsafe.Pointer(Str(caption))), uintptr(flags))
	return int(r)
}

func CreateMenu() uintptr      { r, _, _ := procCreateMenu.Call(); return r }
func CreatePopupMenu() uintptr { r, _, _ := procCreatePopupMenu.Call(); return r }

// TextHeight returns the height of text drawn with font, wrapped at width
// pixels (as a multi-line STATIC control shows it).
func TextHeight(font uintptr, text string, width int32) int32 {
	const dtCalcRect, dtWordBreak, dtNoPrefix, dtEditControl = 0x400, 0x10, 0x800, 0x2000
	dc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, dc)
	old, _, _ := procSelectObject.Call(dc, font)
	defer procSelectObject.Call(dc, old)
	rc := RECT{Right: width}
	u, _ := syscall.UTF16FromString(text)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), dtCalcRect|dtWordBreak|dtNoPrefix|dtEditControl)
	return rc.Bottom - rc.Top
}

// CheckMenuItem shows or hides the check mark of a menu command.
func CheckMenuItem(menu uintptr, id int, checked bool) {
	flags := uintptr(MF_UNCHECKED)
	if checked {
		flags = MF_CHECKED
	}
	procCheckMenuItem.Call(menu, uintptr(id), flags)
}

func AppendMenu(menu uintptr, flags uint32, id uintptr, text string) {
	procAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(Str(text))))
}

func SetMenu(hwnd, menu uintptr) { procSetMenu.Call(hwnd, menu) }

// SystemDPI is the screen DPI (96 = 100 %).
func SystemDPI() int {
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return 96
	}
	defer procReleaseDC.Call(0, dc)
	r, _, _ := procGetDeviceCaps.Call(dc, LOGPIXELSX)
	if r == 0 {
		return 96
	}
	return int(r)
}

// CreateFont creates a font; height is in pixels (negative = character height).
func CreateFont(height int32, weight int32, face string) uintptr {
	r, _, _ := procCreateFontW.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(unsafe.Pointer(Str(face))))
	return r
}

// CreateFixedFont creates a fixed-width font (face, or another fixed-width
// one when it is missing).
func CreateFixedFont(height int32, face string) uintptr {
	r, _, _ := procCreateFontW.Call(uintptr(height), 0, 0, 0, 400, 0, 0, 0,
		1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 1|0x30 /*FIXED_PITCH|FF_MODERN*/, uintptr(unsafe.Pointer(Str(face))))
	return r
}

func CreateSolidBrush(color uint32) uintptr {
	r, _, _ := procCreateSolidBrush.Call(uintptr(color))
	return r
}

func SetTextColor(hdc uintptr, color uint32) { procSetTextColor.Call(hdc, uintptr(color)) }
func SetBkColor(hdc uintptr, color uint32)   { procSetBkColor.Call(hdc, uintptr(color)) }
func SetBkMode(hdc uintptr, mode int)        { procSetBkMode.Call(hdc, uintptr(mode)) }

// CreateMutex creates a named mutex; existed reports whether it already existed.
func CreateMutex(name string) (handle uintptr, existed bool) {
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(Str(name))))
	return h, err == syscall.Errno(ERROR_ALREADY_EXISTS)
}

// ShellOpen opens a file, folder or URL with its default program.
//
// It reports false when Windows could not open it (for example when no
// program is set up for that type of file).
func ShellOpen(hwnd uintptr, target string) bool {
	r, _, _ := procShellExecuteW.Call(hwnd, uintptr(unsafe.Pointer(Str("open"))), uintptr(unsafe.Pointer(Str(target))), 0, 0, SW_SHOWNORMAL)
	return r > 32 // ShellExecute returns a value above 32 on success
}

// ShowInExplorer opens the folder of path in Explorer with the file selected.
func ShowInExplorer(hwnd uintptr, path string) {
	procShellExecuteW.Call(hwnd, uintptr(unsafe.Pointer(Str("open"))), uintptr(unsafe.Pointer(Str("explorer.exe"))),
		uintptr(unsafe.Pointer(Str("/select,\""+path+"\""))), 0, SW_SHOWNORMAL)
}

// SaveFileDialog asks for a file name; filter is like "CSV files|*.csv".
// It returns "" when cancelled.
func SaveFileDialog(owner uintptr, title, defaultName, filter, defExt string) string {
	buf := make([]uint16, 1024)
	copy(buf, syscall.StringToUTF16(defaultName))
	f := make([]uint16, 0, len(filter)+2)
	for _, part := range splitFilter(filter) {
		f = append(f, syscall.StringToUTF16(part)...) // includes the NUL separator
	}
	f = append(f, 0)
	ofn := OPENFILENAMEW{
		HwndOwner:   owner,
		LpstrFilter: &f[0],
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  Str(title),
		LpstrDefExt: Str(defExt),
		Flags:       OFN_OVERWRITEPROMPT | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR,
	}
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func splitFilter(filter string) []string {
	var out []string
	start := 0
	for i := 0; i < len(filter); i++ {
		if filter[i] == '|' {
			out = append(out, filter[start:i])
			start = i + 1
		}
	}
	return append(out, filter[start:])
}

// NewCallback wraps a window procedure.
func NewCallback(fn func(hwnd uintptr, msg uint32, w, l uintptr) uintptr) uintptr {
	return syscall.NewCallback(func(hwnd, msg, w, l uintptr) uintptr { return fn(hwnd, uint32(msg), w, l) })
}

// GetDateTime reads a date-time picker (local time).
func GetDateTime(hwnd uintptr) (SYSTEMTIME, bool) {
	var st SYSTEMTIME
	r := SendMessage(hwnd, DTM_GETSYSTEMTIME, 0, uintptr(unsafe.Pointer(&st)))
	return st, r == GDT_VALID
}

// SetDateTime sets a date-time picker (local time).
func SetDateTime(hwnd uintptr, st SYSTEMTIME) {
	SendMessage(hwnd, DTM_SETSYSTEMTIME, GDT_VALID, uintptr(unsafe.Pointer(&st)))
}

// SetDateTimeFormat sets the display format of a date-time picker, e.g. "yyyy-MM-dd HH:mm".
func SetDateTimeFormat(hwnd uintptr, format string) {
	SendMessage(hwnd, DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(Str(format))))
}

// RedrawAll repaints a window and all its children now.
func RedrawAll(hwnd uintptr) {
	const rdwInvalidate, rdwErase, rdwAllChildren, rdwFrame = 0x1, 0x4, 0x80, 0x400
	procRedrawWindow.Call(hwnd, 0, 0, rdwInvalidate|rdwErase|rdwAllChildren|rdwFrame)
}
