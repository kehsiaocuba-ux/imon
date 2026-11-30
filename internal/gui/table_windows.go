//go:build windows

package gui

import (
	"unicode/utf16"
	"unsafe"

	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// table is a report-style ListView in "virtual" mode: the rows live in Go
// and Windows asks for the text of the visible cells only, so lists with
// thousands of checks stay fast.
type table struct {
	hwnd  uintptr
	cols  []Column
	rows  []Row
	ncols int
}

const lvmDeleteColumn = w.LVM_FIRST + 28

func (a *app) newTable(parent uintptr, id int, cols []Column) *table {
	hwnd := w.CreateWindowEx(w.WS_EX_CLIENTEDGE, "SysListView32", "",
		w.WS_CHILD|w.WS_VISIBLE|w.WS_TABSTOP|w.LVS_REPORT|w.LVS_SINGLESEL|w.LVS_SHOWSELALWAYS|w.LVS_OWNERDATA|w.LVS_NOSORTHEADER,
		0, 0, 100, 100, parent, uintptr(id), a.inst)
	w.SendMessage(hwnd, w.WM_SETFONT, a.font, 1)
	w.SendMessage(hwnd, w.LVM_SETEXTENDEDLISTVIEWSTYLE, 0, w.LVS_EX_FULLROWSELECT|w.LVS_EX_GRIDLINES|w.LVS_EX_DOUBLEBUFFER)
	t := &table{hwnd: hwnd}
	t.setColumns(a, cols)
	a.tables = append(a.tables, t)
	return t
}

// setColumns replaces the columns (the details list changes with the category).
func (t *table) setColumns(a *app, cols []Column) {
	for i := t.ncols - 1; i >= 0; i-- {
		w.SendMessage(t.hwnd, lvmDeleteColumn, uintptr(i), 0)
	}
	for i, c := range cols {
		title := w.Str(c.Title)
		col := w.LVCOLUMNW{Mask: w.LVCF_FMT | w.LVCF_WIDTH | w.LVCF_TEXT | w.LVCF_SUBITEM, Cx: a.px(c.Width), PszText: title, ISubItem: int32(i)}
		if c.Right {
			col.Fmt = w.LVCFMT_RIGHT
		}
		w.SendMessage(t.hwnd, w.LVM_INSERTCOLUMNW, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	t.cols, t.ncols = cols, len(cols)
}

// setRows shows rows, keeping the scroll position and selection when possible.
func (t *table) setRows(rows []Row) {
	t.rows = rows
	w.SendMessage(t.hwnd, w.LVM_SETITEMCOUNT, uintptr(len(rows)), w.LVSICF_NOINVALIDATEALL|w.LVSICF_NOSCROLL)
	w.InvalidateRect(t.hwnd, false)
}

// selected is the index of the selected row, or -1.
func (t *table) selected() int {
	r := w.SendMessage(t.hwnd, w.LVM_GETNEXTITEM, ^uintptr(0), w.LVNI_SELECTED)
	i := int(int32(r))
	if i >= len(t.rows) {
		return -1
	}
	return i
}

// selectRow selects row i (or clears the selection with -1).
func (t *table) selectRow(i int) {
	item := w.LVITEMW{StateMask: w.LVIS_SELECTED | w.LVIS_FOCUSED}
	w.SendMessage(t.hwnd, w.LVM_SETITEMSTATE, ^uintptr(0), uintptr(unsafe.Pointer(&item))) // clear all
	if i >= 0 && i < len(t.rows) {
		item.State = w.LVIS_SELECTED | w.LVIS_FOCUSED
		w.SendMessage(t.hwnd, w.LVM_SETITEMSTATE, uintptr(i), uintptr(unsafe.Pointer(&item)))
		w.SendMessage(t.hwnd, w.LVM_ENSUREVISIBLE, uintptr(i), 0)
	}
}

func (t *table) cell(row, col int) Cell {
	if row < 0 || row >= len(t.rows) || col < 0 || col >= len(t.rows[row]) {
		return Cell{}
	}
	return t.rows[row][col]
}

// dispInfo answers LVN_GETDISPINFO: copy the cell text into Windows' buffer.
func (t *table) dispInfo(di *w.NMLVDISPINFOW) {
	if di.Item.Mask&w.LVIF_TEXT == 0 || di.Item.PszText == nil || di.Item.CchTextMax <= 0 {
		return
	}
	text := utf16.Encode([]rune(t.cell(int(di.Item.IItem), int(di.Item.ISubItem)).Text))
	buf := unsafe.Slice(di.Item.PszText, di.Item.CchTextMax)
	n := copy(buf[:len(buf)-1], text)
	buf[n] = 0
}

// customDraw colours cells by tone (NM_CUSTOMDRAW).
func (t *table) customDraw(a *app, cd *w.NMLVCUSTOMDRAW) uintptr {
	switch cd.Nmcd.DrawStage {
	case w.CDDS_PREPAINT:
		return w.CDRF_NOTIFYITEMDRAW
	case w.CDDS_ITEMPREPAINT:
		return w.CDRF_NOTIFYSUBITEMDRAW
	case w.CDDS_ITEMPREPAINT | w.CDDS_SUBITEM:
		cd.ClrText = a.toneColor(t.cell(int(cd.Nmcd.ItemSpec), int(cd.ISubItem)).Tone)
		return w.CDRF_DODEFAULT
	}
	return w.CDRF_DODEFAULT
}
