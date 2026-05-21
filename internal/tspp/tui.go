package tspp

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var (
	colorPanelBg     = tcell.NewHexColor(0x10141d)
	colorPanelAlt    = tcell.NewHexColor(0x161b26)
	colorBorder      = tcell.NewHexColor(0x2d3748)
	colorBorderFocus = tcell.NewHexColor(0x61afef)
	colorTitle       = tcell.NewHexColor(0x8bd5ca)
	colorSubtle      = tcell.NewHexColor(0x94a3b8)
	colorHeaderBg    = tcell.NewHexColor(0x1e293b)
	colorHeaderFg    = tcell.NewHexColor(0xe2e8f0)
	colorStatusBg    = tcell.NewHexColor(0x0f172a)
	colorStatusFg    = tcell.NewHexColor(0xe2e8f0)
)

type TUI struct {
	manager *Manager
	tr      *Translator

	app     *tview.Application
	pages   *tview.Pages
	queue   *queueView
	header  *tview.TextView
	help    *tview.TextView
	details *tview.TextView
	status  *tview.TextView

	rows         []Row
	selected     int
	runErr       error
	commandCache map[string]string
	refreshStop  chan struct{}
}

func NewTUI(manager *Manager) *TUI {
	ui := &TUI{
		manager:      manager,
		tr:           NewTranslator(),
		app:          tview.NewApplication(),
		pages:        tview.NewPages(),
		commandCache: make(map[string]string),
		refreshStop:  make(chan struct{}),
	}
	ui.buildUI()
	return ui
}

func (ui *TUI) Run() error {
	if err := ui.refresh(""); err != nil {
		return err
	}

	ui.app.SetRoot(ui.pages, true).
		SetFocus(ui.queue).
		SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyCtrlC {
				ui.runErr = ErrInterrupted
				ui.app.Stop()
				return nil
			}
			return event
		})
	ui.startAutoRefresh()

	if err := ui.app.Run(); err != nil {
		close(ui.refreshStop)
		return err
	}
	close(ui.refreshStop)
	return ui.runErr
}

func (ui *TUI) layout() tview.Primitive {
	return tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(ui.header, 1, 0, false).
		AddItem(ui.help, 1, 0, false).
		AddItem(ui.queue, 0, 2, true).
		AddItem(ui.details, 0, 2, false).
		AddItem(ui.status, 1, 0, false)
}

func (ui *TUI) buildUI() {
	ui.header = tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(false).
		SetTextAlign(tview.AlignLeft)
	ui.header.SetBackgroundColor(colorPanelBg)
	ui.header.SetTextColor(colorTitle)
	ui.header.SetText(" " + ui.tr.T("title.queue") + " ")

	ui.help = tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	ui.help.SetBackgroundColor(colorPanelAlt)
	ui.help.SetTextColor(colorSubtle)
	ui.help.SetText(ui.tr.T("help.compact"))

	ui.queue = newQueueView(ui.tr)
	ui.queue.onChange = func(index int) {
		if index >= 0 && index < len(ui.rows) {
			ui.selected = index
			ui.refreshDetails()
		}
	}
	ui.queue.handler = ui.handleQueueInput

	ui.details = tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(false).
		SetScrollable(true)
	ui.details.SetTitle(" " + ui.tr.T("title.full_command") + " ")
	ui.details.SetTitleColor(colorTitle)
	ui.details.SetBorder(true)
	ui.details.SetBorderColor(colorBorderFocus)
	ui.details.SetBackgroundColor(colorPanelAlt)
	ui.details.SetTextColor(colorHeaderFg)

	ui.status = tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	ui.status.SetBackgroundColor(colorStatusBg)
	ui.status.SetTextColor(colorStatusFg)

	ui.pages.AddPage("main", ui.layout(), true, true)
}

func (ui *TUI) refresh(status string) error {
	header, rows, err := ui.manager.Refresh()
	if err != nil {
		return err
	}
	ui.rows = rows
	ui.commandCache = make(map[string]string)
	if ui.selected >= len(ui.rows) {
		ui.selected = max(0, len(ui.rows)-1)
	}
	ui.refreshTable(header)
	ui.refreshDetails()
	ui.setStatus(status)
	return nil
}

func (ui *TUI) refreshTable(_ string) {
	ui.header.SetText(" " + ui.tr.T("title.queue") + " ")
	ui.queue.SetRows(ui.rows, ui.selected)
}

func (ui *TUI) refreshDetails() {
	if len(ui.rows) == 0 {
		ui.details.SetText(ui.tr.T("empty.tasks"))
		return
	}
	row := ui.rows[ui.selected]
	command := row.Command
	if exact, ok := ui.commandCache[row.ID]; ok && exact != "" {
		command = exact
	} else if exact, err := ui.manager.JobCommand(row.ID); err == nil && exact != "" {
		ui.commandCache[row.ID] = exact
		command = exact
	}
	lines := strings.Split(command, "\n")
	var wrapped []string
	_, _, width, _ := ui.details.GetInnerRect()
	width = max(20, width)
	for _, line := range lines {
		wrapped = append(wrapped, wrapByWidth(line, width)...)
	}
	ui.details.SetText(strings.Join(wrapped, "\n"))
}

func (ui *TUI) setStatus(message string) {
	if message == "" {
		message = fmt.Sprintf(ui.tr.T("status.tasks"), len(ui.rows))
	}
	ui.status.SetText(" " + message)
}

func (ui *TUI) refreshQuiet() {
	if err := ui.refresh(""); err != nil {
		ui.setStatus(err.Error())
	}
}

func (ui *TUI) startAutoRefresh() {
	ticker := time.NewTicker(2 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ui.refreshStop:
				return
			case <-ticker.C:
				ui.app.QueueUpdateDraw(func() {
					ui.refreshQuiet()
				})
			}
		}
	}()
}

func (ui *TUI) handleQueueInput(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyEnter:
		ui.app.Stop()
		return nil
	case event.Key() == tcell.KeyDelete || event.Key() == tcell.KeyDEL:
		if len(ui.rows) == 0 {
			return nil
		}
		current := ui.rows[ui.selected]
		if err := ui.manager.Remove(current.ID); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		if err := ui.refresh(ui.tr.T("status.removed")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Key() == tcell.KeyCtrlK:
		if len(ui.rows) == 0 {
			return nil
		}
		if err := ui.manager.KillJob(ui.rows[ui.selected].ID); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		if err := ui.refresh(ui.tr.T("status.killed")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Key() == tcell.KeyUp:
		if ui.selected > 0 {
			ui.selected--
			ui.queue.SetSelected(ui.selected)
			ui.refreshDetails()
		}
		return nil
	case event.Key() == tcell.KeyDown:
		if ui.selected < len(ui.rows)-1 {
			ui.selected++
			ui.queue.SetSelected(ui.selected)
			ui.refreshDetails()
		}
		return nil
	case event.Rune() == 'k':
		if ui.selected > 0 {
			ui.selected--
			ui.queue.SetSelected(ui.selected)
			ui.refreshDetails()
		}
		return nil
	case event.Rune() == 'j':
		if ui.selected < len(ui.rows)-1 {
			ui.selected++
			ui.queue.SetSelected(ui.selected)
			ui.refreshDetails()
		}
		return nil
	case event.Rune() == 'c':
		if len(ui.rows) == 0 {
			return nil
		}
		text := ui.rows[ui.selected].Command
		if exact, ok := ui.commandCache[ui.rows[ui.selected].ID]; ok && exact != "" {
			text = exact
		}
		if err := ui.manager.Copy(text); err != nil {
			ui.setStatus(fmt.Sprintf(ui.tr.T("status.copy_failed"), err))
			return nil
		}
		ui.setStatus(ui.tr.T("status.copied"))
		ui.refreshQuiet()
		return nil
	case event.Rune() == 'x':
		if len(ui.rows) == 0 {
			return nil
		}
		if err := ui.manager.KillJob(ui.rows[ui.selected].ID); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		if err := ui.refresh(ui.tr.T("status.killed")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Rune() == 'v':
		ui.showSelectedCommandResult(ui.tr.T("modal.job_output"), func(id string) (string, error) {
			return ui.manager.JobOutput(id)
		})
		return nil
	case event.Rune() == 'i':
		ui.showSelectedCommandResult(ui.tr.T("modal.job_info"), func(id string) (string, error) {
			return ui.manager.JobInfo(id)
		})
		return nil
	case event.Rune() == 'o':
		ui.showSelectedCommandResult(ui.tr.T("modal.output_file"), func(id string) (string, error) {
			return ui.manager.JobOutputFile(id)
		})
		return nil
	case event.Rune() == 'P':
		ui.showSelectedCommandResult(ui.tr.T("modal.job_pid"), func(id string) (string, error) {
			return ui.manager.JobPID(id)
		})
		return nil
	case event.Rune() == 'u':
		if len(ui.rows) == 0 {
			return nil
		}
		if err := ui.manager.BringToFront(ui.rows[ui.selected].ID); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		if err := ui.refresh(ui.tr.T("status.moved")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Rune() == 'C':
		if err := ui.manager.ClearFinished(); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		if err := ui.refresh(ui.tr.T("status.cleared")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Rune() == 'K':
		if err := ui.manager.KillServer(); err != nil {
			ui.setStatus(err.Error())
			return nil
		}
		ui.setStatus(ui.tr.T("status.stopped"))
		return nil
	case event.Rune() == 'p':
		if err := ui.refresh(ui.tr.T("status.refreshed")); err != nil {
			ui.setStatus(err.Error())
		}
		return nil
	case event.Rune() == '?':
		ui.showHelp()
		return nil
	case event.Rune() == 'q':
		ui.app.Stop()
		return nil
	}
	return event
}

func (ui *TUI) showSelectedCommandResult(title string, fn func(id string) (string, error)) {
	if len(ui.rows) == 0 {
		return
	}
	result, err := fn(ui.rows[ui.selected].ID)
	if err != nil {
		ui.setStatus(err.Error())
		return
	}
	if strings.TrimSpace(result) == "" {
		result = ui.tr.T("empty.value")
	}
	ui.showModalText(title, result, true)
}

func (ui *TUI) showHelp() {
	text := strings.Join([]string{
		ui.tr.T("help.navigation"),
		ui.tr.T("help.nav_move"),
		ui.tr.T("help.nav_quit"),
		"",
		ui.tr.T("help.selected"),
		ui.tr.T("help.copy"),
		ui.tr.T("help.kill"),
		ui.tr.T("help.remove"),
		ui.tr.T("help.output"),
		ui.tr.T("help.info"),
		ui.tr.T("help.outfile"),
		ui.tr.T("help.pid"),
		ui.tr.T("help.urgent"),
		"",
		ui.tr.T("help.queue"),
		ui.tr.T("help.refresh"),
		ui.tr.T("help.clear"),
		ui.tr.T("help.stop"),
		"",
		ui.tr.T("help.close"),
	}, "\n")
	ui.showModalText(ui.tr.T("title.common_cmds"), text, false)
}

func (ui *TUI) showModalText(title, content string, refreshOnClose bool) {
	view := tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(true).
		SetScrollable(true)
	view.SetBorder(true)
	view.SetTitle(" " + title + " ")
	view.SetTitleColor(colorTitle)
	view.SetBorderColor(colorBorderFocus)
	view.SetBackgroundColor(colorPanelAlt)
	view.SetTextColor(colorHeaderFg)
	view.SetText(content)
	view.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Key() == tcell.KeyEsc:
			ui.pages.HidePage("modal")
			ui.app.SetFocus(ui.queue)
			if refreshOnClose {
				ui.refreshQuiet()
			}
			return nil
		case event.Rune() == 'q':
			ui.pages.HidePage("modal")
			ui.app.SetFocus(ui.queue)
			if refreshOnClose {
				ui.refreshQuiet()
			}
			return nil
		}
		return event
	})

	_, _, screenW, screenH := ui.pages.GetRect()
	if screenW <= 0 {
		screenW = 100
	}
	if screenH <= 0 {
		screenH = 30
	}
	width := min(max(60, longestLineWidth(content)+4), max(40, screenW-4))
	height := min(max(12, strings.Count(content, "\n")+4), max(10, screenH-4))

	ui.pages.RemovePage("modal")
	ui.pages.AddPage("modal", centered(width, height, view), true, true)
	ui.app.SetFocus(view)
}

func centered(width, height int, primitive tview.Primitive) tview.Primitive {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(
			tview.NewFlex().
				SetDirection(tview.FlexRow).
				AddItem(nil, 0, 1, false).
				AddItem(primitive, height, 1, true).
				AddItem(nil, 0, 1, false),
			width, 1, true,
		).
		AddItem(nil, 0, 1, false)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func longestLineWidth(text string) int {
	longest := 0
	for _, line := range strings.Split(text, "\n") {
		width := 0
		for _, r := range line {
			width += runeWidth(r)
		}
		longest = max(longest, width)
	}
	return longest
}
