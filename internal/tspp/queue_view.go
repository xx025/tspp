package tspp

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type queueView struct {
	*tview.Box
	tr       *Translator
	rows     []Row
	selected int
	onChange func(int)
	handler  func(*tcell.EventKey) *tcell.EventKey
}

func newQueueView(tr *Translator) *queueView {
	q := &queueView{
		Box: tview.NewBox().
			SetBorder(true).
			SetTitle(" " + tr.T("title.tasks") + " "),
		tr: tr,
	}
	q.SetTitleColor(colorTitle)
	q.SetBorderColor(colorBorder)
	q.SetBackgroundColor(colorPanelBg)
	return q
}

func (q *queueView) SetRows(rows []Row, selected int) {
	q.rows = rows
	q.selected = selected
}

func (q *queueView) SetSelected(index int) {
	q.selected = index
	if q.onChange != nil {
		q.onChange(index)
	}
}

func (q *queueView) Draw(screen tcell.Screen) {
	q.Box.DrawForSubclass(screen, q)
	x, y, w, h := q.GetInnerRect()
	if w <= 0 || h <= 0 {
		return
	}

	headerStyle := tcell.StyleDefault.Foreground(colorHeaderFg).Background(colorHeaderBg).Bold(true)
	rowStyle := tcell.StyleDefault.Foreground(colorHeaderFg).Background(colorPanelBg)
	selectedStyle := tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.NewHexColor(0x38bdf8)).Bold(true)

	q.clearLine(screen, x, y, w, headerStyle)
	q.drawColumns(screen, x, y, w, headerStyle, q.tr.T("header.id"), q.tr.T("header.state"), q.tr.T("header.output"), q.tr.T("header.error"), q.tr.T("header.times"), q.tr.T("header.command"))

	if len(q.rows) == 0 {
		if h > 1 {
			q.clearLine(screen, x, y+1, w, rowStyle)
			q.drawText(screen, x, y+1, w, q.tr.T("empty.tasks"), rowStyle)
		}
		return
	}

	visible := h - 1
	start := 0
	if q.selected >= visible {
		start = q.selected - visible + 1
	}
	for screenRow := 0; screenRow < visible && start+screenRow < len(q.rows); screenRow++ {
		rowIndex := start + screenRow
		row := q.rows[rowIndex]
		style := rowStyle
		if rowIndex == q.selected {
			style = selectedStyle
		}
		yy := y + 1 + screenRow
		q.clearLine(screen, x, yy, w, style)
		q.drawColumns(screen, x, yy, w, style, row.ID, row.State, row.Output, row.Error, row.Time, row.CommandUI)
	}
}

func (q *queueView) drawColumns(screen tcell.Screen, x, y, totalWidth int, style tcell.Style, id, state, output, errLevel, times, command string) {
	gap := 2
	colX := x
	drawCol := func(text string, width int, right bool) {
		if width <= 0 || colX >= x+totalWidth {
			return
		}
		available := min(width, x+totalWidth-colX)
		if right {
			text = padDisplay(text, available, true)
		} else {
			text = padDisplay(text, available, false)
		}
		q.drawText(screen, colX, y, available, text, style)
		colX += available + gap
	}

	drawCol(id, colIDWidth, true)
	drawCol(state, colStateWidth, false)
	drawCol(output, colOutputWidth, false)
	drawCol(errLevel, colErrWidth, true)
	drawCol(times, colTimeWidth, true)
	if colX < x+totalWidth {
		q.drawText(screen, colX, y, x+totalWidth-colX, command, style)
	}
}

func (q *queueView) drawText(screen tcell.Screen, x, y, width int, text string, style tcell.Style) {
	text = truncateDisplay(text, width)
	xx := x
	for _, r := range text {
		if xx >= x+width {
			break
		}
		screen.SetContent(xx, y, r, nil, style)
		xx += runeWidth(r)
	}
}

func (q *queueView) clearLine(screen tcell.Screen, x, y, width int, style tcell.Style) {
	for i := 0; i < width; i++ {
		screen.SetContent(x+i, y, ' ', nil, style)
	}
}

func (q *queueView) InputHandler() func(event *tcell.EventKey, setFocus func(p tview.Primitive)) {
	if q.handler == nil {
		return nil
	}
	return q.WrapInputHandler(func(event *tcell.EventKey, setFocus func(p tview.Primitive)) {
		q.handler(event)
	})
}
