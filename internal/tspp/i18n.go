package tspp

import (
	"os"
	"strings"
)

type Translator struct {
	lang string
}

func NewTranslator() *Translator {
	lang := os.Getenv("LC_ALL")
	if lang == "" {
		lang = os.Getenv("LANG")
	}
	lang = strings.ToLower(lang)
	if strings.HasPrefix(lang, "zh") {
		return &Translator{lang: "zh"}
	}
	return &Translator{lang: "en"}
}

func (tr *Translator) T(key string) string {
	if tr.lang == "zh" {
		if value, ok := zh[key]; ok {
			return value
		}
	}
	if value, ok := en[key]; ok {
		return value
	}
	return key
}

var en = map[string]string{
	"title.queue":        "Task Spooler Queue",
	"title.tasks":        "Tasks",
	"title.full_command": "Full Command",
	"title.common_cmds":  "Common Commands",
	"status.tasks":       "%d task(s)",
	"status.copied":      "Copied!",
	"status.removed":     "Removed",
	"status.killed":      "Killed",
	"status.moved":       "Moved to front",
	"status.cleared":     "Cleared finished jobs",
	"status.stopped":     "Task spooler server stopped",
	"status.refreshed":   "Refreshed",
	"status.copy_failed": "Copy failed: %v",
	"empty.tasks":        "(no tasks)",
	"empty.value":        "(empty)",
	"header.id":          "ID",
	"header.state":       "State",
	"header.output":      "Output",
	"header.error":       "E-Level",
	"header.times":       "Times",
	"header.command":     "Command",
	"modal.job_output":   "Job Output",
	"modal.job_info":     "Job Info",
	"modal.output_file":  "Output File",
	"modal.job_pid":      "Job PID",
	"help.compact":       " [::b]j/k[-:-:-] move  [::b]x[-:-:-] kill  [::b]Del[-:-:-] remove  [::b]c[-:-:-] copy  [::b]v[-:-:-] output  [::b]?[-:-:-] help ",
	"help.navigation":    "Navigation",
	"help.nav_move":      "  Up/Down or j/k: move selection",
	"help.nav_quit":      "  Enter or q: quit",
	"help.selected":      "Selected task",
	"help.copy":          "  c: copy full command",
	"help.kill":          "  x or Ctrl-K: send SIGTERM to selected task (tsp -k <id>)",
	"help.remove":        "  Delete: kill and remove task",
	"help.output":        "  v: show recent job output",
	"help.info":          "  i: show job info",
	"help.outfile":       "  o: show output file path",
	"help.pid":           "  P: show job pid",
	"help.urgent":        "  u: move task to the front",
	"help.queue":         "Queue",
	"help.refresh":       "  p: refresh list",
	"help.clear":         "  C: clear finished jobs",
	"help.stop":          "  K: stop task spooler server",
	"help.close":         "Press Esc or q to close this window.",
}

var zh = map[string]string{
	"title.queue":        "任务队列",
	"title.tasks":        "任务",
	"title.full_command": "完整命令",
	"title.common_cmds":  "常用命令",
	"status.tasks":       "%d 个任务",
	"status.copied":      "已复制",
	"status.removed":     "已移除",
	"status.killed":      "已终止",
	"status.moved":       "已提到队首",
	"status.cleared":     "已清理完成任务",
	"status.stopped":     "Task spooler 服务已停止",
	"status.refreshed":   "已刷新",
	"status.copy_failed": "复制失败: %v",
	"empty.tasks":        "(没有任务)",
	"empty.value":        "(空)",
	"header.id":          "ID",
	"header.state":       "状态",
	"header.output":      "输出",
	"header.error":       "错误码",
	"header.times":       "时间",
	"header.command":     "命令",
	"modal.job_output":   "任务输出",
	"modal.job_info":     "任务信息",
	"modal.output_file":  "输出文件",
	"modal.job_pid":      "任务 PID",
	"help.compact":       " [::b]j/k[-:-:-] 移动  [::b]x[-:-:-] 终止  [::b]Del[-:-:-] 删除  [::b]c[-:-:-] 复制  [::b]v[-:-:-] 输出  [::b]?[-:-:-] 帮助 ",
	"help.navigation":    "导航",
	"help.nav_move":      "  上/下 或 j/k: 移动选择",
	"help.nav_quit":      "  Enter 或 q: 退出",
	"help.selected":      "选中任务",
	"help.copy":          "  c: 复制完整命令",
	"help.kill":          "  x 或 Ctrl-K: 发送 SIGTERM 终止任务",
	"help.remove":        "  Delete: 终止并移除任务",
	"help.output":        "  v: 查看最近输出",
	"help.info":          "  i: 查看任务信息",
	"help.outfile":       "  o: 查看输出文件路径",
	"help.pid":           "  P: 查看任务 pid",
	"help.urgent":        "  u: 将任务提到队首",
	"help.queue":         "队列",
	"help.refresh":       "  p: 刷新列表",
	"help.clear":         "  C: 清理已完成任务",
	"help.stop":          "  K: 停止 task spooler 服务",
	"help.close":         "按 Esc 或 q 关闭此窗口。",
}
