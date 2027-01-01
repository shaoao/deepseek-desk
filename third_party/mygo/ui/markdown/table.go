package markdown

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

var (
	tableCopyAt    sync.Map // table hash -> time.Time of the last copy
	tableCopyIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="7" y="7" width="9.5" height="9.5" rx="2"/><path d="M5.2 12.8H4.7A1.7 1.7 0 0 1 3 11.1V4.7A1.7 1.7 0 0 1 4.7 3h6.4A1.7 1.7 0 0 1 12.8 4.7v.4"/></svg>`))
	tableCheckIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 10.5l3.4 3.4 7.6-8"/></svg>`))
)

// tableCopyKey hashes a table's Markdown source to a stable key for the
// copy-feedback state, independent of where the block sits in the view.
func tableCopyKey(src string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(src); i++ {
		h ^= uint64(src[i])
		h *= 1099511628211
	}
	return h
}

// tableState keeps a table's column widths, which only grow while the
// table is being written, so that its columns do not jump as its cells
// fill.
type tableState struct {
	widths []float32
	seen   bool
}

// table builds a table: rows of cells as wide as their column's widest,
// up to Theme.TableMaxColumn, which wrap beyond, scrolling sideways when
// wider than the view.
func (st *viewState) table(c *ui.Context, i int, base spanStyle) ui.Element {
	d := st.doc
	th := &st.th
	b := d.Block(i)
	// A table reveals by rows: each row element takes the frontier's
	// opacity and blur as one piece, borders and background included.
	// Cell spans are therefore built crisp, or the text would blur twice.
	savedLook := st.look
	st.look = nil
	defer func() { st.look = savedLook }()
	if st.tables == nil {
		st.tables = map[int]*tableState{}
	}
	ts := st.tables[b.Start]
	if ts == nil {
		ts = &tableState{}
		st.tables[b.Start] = ts
	}
	ts.seen = true
	cols := len(b.Align)
	padX, padY := th.em(th.TableCellPadding[0]), th.em(th.TableCellPadding[1])
	maxW := th.em(th.TableMaxColumn)
	// The widths of the columns, from their cells' text.
	widths := make([]float32, cols)
	if b.Open {
		copy(widths, ts.widths)
	}
	for r := i + 1; r < d.Block(i).Next; r = d.Block(r).Next {
		row := d.Block(r)
		k := 0
		for cell := r + 1; cell < d.Block(r).Next; cell = d.Block(cell).Next {
			if k >= cols {
				break
			}
			s := base
			if row.Header {
				s.weight = th.StrongWeight
			}
			p := st.para(cell, s)
			if !p.measured {
				p.width, p.measured = 0, true
				for _, pc := range p.pieces {
					pw, _ := c.MeasureText(0, pc.spans...)
					p.width += pw
				}
			}
			widths[k] = max(widths[k], min(p.width, maxW)+2*padX+1)
			k++
		}
	}
	ts.widths = append(ts.widths[:0], widths...)
	markdown := strings.TrimSpace(d.Source()[b.Start:b.End])
	tkey := tableCopyKey(markdown)
	copied := false
	if v, ok := tableCopyAt.Load(tkey); ok {
		if at, ok := v.(time.Time); ok && c.Now().Sub(at) < 1400*time.Millisecond {
			copied = true
		}
	}
	outer := ui.Box(c).Key("mdtable:" + uintKey(tkey)).AlignSelf(ui.Start)
	outer.Children(func() {
		scroll := ui.ScrollHorizontal(c).AlignSelf(ui.Stretch)
		scroll.Children(func() {
			grid := ui.Column(c).Clip().Shrink(0).Role(ui.RoleTable)
			if th.Hand {
				grid.DrawOver(func(pt *ui.Painter, r ui.Rect) {
					if r.W < 8 || r.H < 8 {
						return
					}
					ins := float32(1.15)
					handLineH(pt, r.X+ins+3, r.X+r.W-ins-3, r.Y+ins, 1.15, th.TableBorder, 0.95, 0x71A1)
					handLineH(pt, r.X+ins+3, r.X+r.W-ins-3, r.Y+r.H-ins, 1.15, th.TableBorder, 0.95, 0x71A2)
					handLineV(pt, r.X+ins, r.Y+ins+3, r.Y+r.H-ins-3, 1.15, th.TableBorder, 0.9, 0x71A3)
					handLineV(pt, r.X+r.W-ins, r.Y+ins+3, r.Y+r.H-ins-3, 1.15, th.TableBorder, 0.9, 0x71A4)
				})
			} else {
				grid = grid.Border(1, th.TableBorder).Radius(th.em(0.3))
			}
			grid.Children(func() {
				n := 0
				for r := i + 1; r < d.Block(i).Next; r = d.Block(r).Next {
					row := d.Block(r)
					rowEl := ui.Row(c).Role(ui.RoleRow).AlignItems(ui.Stretch)
					if row.Header {
						rowEl.Background(th.TableHeader)
					} else if n%2 == 1 && th.TableStripe.A > 0 {
						rowEl.Background(th.TableStripe)
					}
					if n > 0 {
						if th.Hand {
							seed := uint32(n)*733 + uint32(row.Start)*17
							rowEl.DrawOver(func(pt *ui.Painter, r ui.Rect) {
								if r.W < 8 {
									return
								}
								handLineH(pt, r.X+2, r.X+r.W-2, r.Y+0.6, 1.05, th.TableBorder, 0.9, seed)
							})
						} else {
							rowEl.BorderWidth(1, 0, 0, 0).BorderColor(th.TableBorder)
						}
					}
					if savedLook != nil {
						savedLook(row.Start).apply(rowEl)
					}
					header := row.Header
					rowEl.Children(func() {
						k := 0
						for cell := r + 1; cell < d.Block(r).Next; cell = d.Block(cell).Next {
							if k >= cols {
								break
							}
							s := base
							role := ui.RoleCell
							if header {
								s.weight = th.StrongWeight
								role = ui.RoleColumnHeader
							}
							box := ui.Column(c).Width(widths[k]).Padding(padY, padX).Role(role)
							if k > 0 {
								if th.Hand {
									colSeed := uint32(k)*911 + uint32(row.Start)*31
									box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
										if r.H < 8 {
											return
										}
										handLineV(pt, r.X+0.4, r.Y+2, r.Y+r.H-2, 1.05, th.TableBorder, 0.85, colSeed)
									})
								} else {
									box.BorderWidth(0, 0, 0, 1).BorderColor(th.TableBorder)
								}
							}
							align := ui.Start
							switch b.Align[k] {
							case parser.AlignCenter:
								align = ui.Center
							case parser.AlignRight:
								align = ui.End
							}
							box.Children(func() { st.paragraph(c, cell, s).TextAlign(align) })
							k++
						}
					})
					n++
				}
			})
		})

		// Copy button floats at the table's top-right corner: it fades and
		// slides in only while the pointer is over the table, and morphs to
		// a check mark for a moment after copying the Markdown source.
		hovered := outer.Hovered()
		btn := ui.Box(c).Key("mdtable-copy").Size(24, 24).Radius(7).Center().
			Absolute().Right(4).Top(4).Cursor(ui.CursorPointer).Label("复制表格").
			Tooltip("复制表格").Border(1, st.uiTh.Border)
		show := float32(0)
		if hovered || copied {
			show = 1
		}
		popTarget := float32(1)
		if copied {
			popTarget = 1.08
		}
		t := btn.AnimateTo("show", show, ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true})
		pop := btn.AnimateTo("pop", popTarget, ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.3}})
		bgT := st.uiTh.Surface
		if btn.Hovered() && !copied {
			bgT = st.uiTh.SurfaceHover
		}
		bg := btn.AnimateColor("bg", bgT, ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut})
		btn.Background(bg).Opacity(t).Translate(0, (1-t)*-4).Scale(pop, pop).IgnoreInput(t < 0.5)
		btn.Children(func() {
			icon, col := tableCopyIcon, th.Muted
			if copied {
				icon, col = tableCheckIcon, st.uiTh.Accent
			}
			ui.Icon(c, icon).Size(12, 12).TextColor(col)
		})
		if btn.Clicked() {
			c.WriteClipboard(markdown)
			tableCopyAt.Store(tkey, c.Now())
			c.After(1500 * time.Millisecond)
		}
	})
	return outer
}

// uintKey formats a uint64 as decimal without importing strconv for a single
// call site.
func uintKey(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
