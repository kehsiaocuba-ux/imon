//go:build windows

package gui

import (
	"strconv"

	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// pager is the row under a list: « First, ‹ Previous, Next ›, Last », the
// position ("Page 2 of 9 · rows 26-50 of 213") and the rows per page.
type pager struct {
	first, prev, next, last, label, perLabel, perCombo uintptr
	page, per, total                                   int
	onChange                                           func() // the page or the page size changed
}

func (a *app) newPager(parent uintptr, onChange func()) *pager {
	p := &pager{per: PageSizes[0], onChange: onChange}
	p.first = a.button(parent, a.handle(func(uint32) { p.goTo(0) }), "« First")
	p.prev = a.button(parent, a.handle(func(uint32) { p.goTo(p.page - 1) }), "‹ Previous")
	p.next = a.button(parent, a.handle(func(uint32) { p.goTo(p.page + 1) }), "Next ›")
	p.last = a.button(parent, a.handle(func(uint32) { p.goTo(1 << 30) }), "Last »")
	p.label = a.label(parent, 0, "", w.SS_NOPREFIX)
	p.perLabel = a.label(parent, 0, "Rows per page:", 0)
	p.perCombo = a.combo(parent, a.handle(func(code uint32) {
		if code != w.CBN_SELCHANGE {
			return
		}
		i := int(int32(w.SendMessage(p.perCombo, w.CB_GETCURSEL, 0, 0)))
		if i >= 0 && i < len(PageSizes) && PageSizes[i] != p.per {
			p.per, p.page = PageSizes[i], 0
			p.onChange()
		}
	}))
	for _, n := range PageSizes {
		a.comboAdd(p.perCombo, strconv.Itoa(n))
	}
	w.SendMessage(p.perCombo, w.CB_SETCURSEL, 0, 0)
	p.update()
	return p
}

func (p *pager) goTo(page int) {
	page, _, _, _ = Page(p.total, page, p.per)
	if page != p.page {
		p.page = page
		p.onChange()
	}
}

// setTotal sets the number of rows (and, for lists paged by the worker, the page shown).
func (p *pager) setTotal(total int) {
	p.total = total
	p.page, _, _, _ = Page(total, p.page, p.per)
	p.update()
}

// bounds is the range of rows [from, to) of the current page.
func (p *pager) bounds() (int, int) {
	_, _, from, to := Page(p.total, p.page, p.per)
	return from, to
}

func (p *pager) update() {
	_, pages, _, _ := Page(p.total, p.page, p.per)
	w.SetWindowText(p.label, PageText(p.total, p.page, p.per))
	w.EnableWindow(p.first, p.page > 0)
	w.EnableWindow(p.prev, p.page > 0)
	w.EnableWindow(p.next, p.page < pages-1)
	w.EnableWindow(p.last, p.page < pages-1)
	for _, b := range []uintptr{p.first, p.prev, p.next, p.last, p.label} {
		w.InvalidateRect(b, true) // some systems do not repaint a button enabled while hidden
	}
}

// height of a pager row at 100 %.
const pagerHeight = 28

// move lays the pager out on one row starting at (x, y), width wd.
func (p *pager) move(a *app, x, y, wd int32) {
	h := a.px(26)
	bx := x
	for _, b := range []struct {
		h uintptr
		w int
	}{{p.first, 70}, {p.prev, 90}, {p.next, 70}, {p.last, 70}} {
		w.MoveWindow(b.h, bx, y, a.px(b.w), h)
		bx += a.px(b.w) + a.px(4)
	}
	comboW, perW := a.px(70), a.px(95)
	w.MoveWindow(p.perCombo, x+wd-comboW, y+a.px(1), comboW, a.px(200))
	w.MoveWindow(p.perLabel, x+wd-comboW-perW-a.px(4), y+a.px(5), perW, a.px(20))
	w.MoveWindow(p.label, bx+a.px(8), y+a.px(5), x+wd-comboW-perW-a.px(16)-bx, a.px(20))
}

// pagedTable is a list shown one page at a time; the rows are all in memory.
type pagedTable struct {
	*table
	pager *pager
	all   []Row
}

func (a *app) newPagedTable(parent uintptr, id int, cols []Column) *pagedTable {
	pt := &pagedTable{table: a.newTable(parent, id, cols)}
	pt.pager = a.newPager(parent, pt.show)
	return pt
}

// setAll replaces the rows, keeping the current page when it still exists.
func (pt *pagedTable) setAll(rows []Row) {
	pt.all = rows
	pt.show()
}

func (pt *pagedTable) show() {
	pt.pager.setTotal(len(pt.all))
	from, to := pt.pager.bounds()
	pt.table.setRows(pt.all[from:to])
}

// selectedIndex is the index (in all rows) of the selected row, or -1.
func (pt *pagedTable) selectedIndex() int {
	i := pt.table.selected()
	if i < 0 {
		return -1
	}
	from, _ := pt.pager.bounds()
	return from + i
}

// move places the list and its pager (under it) in the rectangle.
func (pt *pagedTable) move(a *app, x, y, wd, ht int32) {
	ph := a.px(pagerHeight)
	w.MoveWindow(pt.hwnd, x, y, wd, ht-ph-a.px(4))
	pt.pager.move(a, x, y+ht-ph, wd)
}
