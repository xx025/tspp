"""
Interactive TUI for tsp output: table + arrow/j/k to select, show full command below.
With arguments, forwards to tsp.
"""
import os
import re
import shutil
import subprocess
import sys


def _tsp_path() -> str:
    """Resolve tsp executable (full path). Avoids EIO on some environments (e.g. WSL)."""
    path = shutil.which("tsp")
    if not path:
        raise SystemExit(
            "tspp requires task-spooler (tsp), which was not found.\n\n"
            "Please install tsp before running tspp.\n\n"
            "  • Source & docs: https://viric.name/soft/ts/\n"
            "  • Debian/Ubuntu: sudo apt install task-spooler\n"
            "  • Other systems: see the repo above for install instructions.\n"
        )
    return path


def copy_to_clipboard(text: str) -> bool:
    """Copy text to system clipboard. Returns True if successful."""
    if not text:
        return False
    for prog in (
        ["xclip", "-selection", "clipboard"],
        ["wl-copy"],
        ["xsel", "-ib"],
    ):
        try:
            r = subprocess.run(
                prog,
                input=text,
                capture_output=True,
                timeout=2,
                text=True,
            )
            # 部分环境在复制成功时也返回非 0，只要未异常就视为成功
            return True
        except (FileNotFoundError, subprocess.TimeoutExpired, OSError):
            continue
    return False


def run() -> None:
    """Entry point: with args exec tsp; else run TUI."""
    tsp = _tsp_path()  # 首先查找，没有则提示安装并退出
    if len(sys.argv) > 1:
        os.execv(tsp, [tsp] + sys.argv[1:])
    main()


def trunc(s: str, w: int) -> str:
    if len(s) <= w:
        return s
    return s[: w - 3] + "..."


def _char_display_width(c: str) -> int:
    """Display width: ASCII 1, CJK/wide 2."""
    if not c:
        return 0
    o = ord(c)
    if o < 0x1100:
        return 1
    if 0x1100 <= o <= 0x115F or 0x2E80 <= o <= 0xA4CF or 0xAC00 <= o <= 0xD7A3 or 0xF900 <= o <= 0xFAFF:
        return 2
    if 0xFE00 <= o <= 0xFE0F:
        return 0
    return 1


def prefix_by_width(s: str, max_cols: int) -> str:
    """Prefix of s that fits in max_cols display columns. Avoids list row wrapping one char on left."""
    if max_cols <= 0:
        return ""
    col = 0
    for i, c in enumerate(s):
        col += _char_display_width(c)
        if col > max_cols:
            return s[:i]
    return s


def wrap_by_width(s: str, max_cols: int) -> list[str]:
    """Split s into lines each at most max_cols display columns. For Full command multi-line display."""
    if max_cols <= 0:
        return [s] if s else []
    result = []
    line: list[str] = []
    col = 0
    for c in s:
        w = _char_display_width(c)
        if col + w > max_cols and line:
            result.append("".join(line))
            line = []
            col = 0
        line.append(c)
        col += w
    if line:
        result.append("".join(line))
    return result


def run_tsp() -> tuple[str, list[tuple[str, str, str]]]:
    """Return (header_line, [(display_row, full_cmd, task_id), ...])."""
    tsp = _tsp_path()
    r = subprocess.run([tsp], capture_output=True, text=True, timeout=30)
    r.check_returncode()
    lines = r.stdout.strip().splitlines()
    if not lines:
        return "", []

    WID, WST, WOUT, WEL, WTM = 5, 14, 22, 8, 20
    GAP = "  "
    MAXCMD = 80

    state_icons = {
        "running": "▶ running",
        "queued": "⏳ queued",
        "finished": "✅ finished",
        "failed": "❌ failed",
    }

    header = (
        f"{'ID':<{WID}}{GAP}{'State':<{WST}}{GAP}{'Output':<{WOUT}}{GAP}"
        f"{'E-Level':<{WEL}}{GAP}{'Times':<{WTM}}{GAP}Command"
    )
    rows = []

    # 合并反斜杠续行：多行命令在 tsp 输出中会占多行，用换行符拼接以保留原始格式
    merged: list[str] = []
    for line in lines[1:]:
        strip = line.strip()
        if not strip:
            continue
        parts = line.split()
        # 新任务行：以数字 ID 开头且第二列为状态
        if len(parts) >= 6 and parts[0].isdigit() and parts[1] in state_icons:
            merged.append(line)
        elif merged:
            # 续行：用换行拼到上一条，Full command 区可展示完整原始命令
            merged[-1] = merged[-1] + "\n" + line

    for line in merged:
        block_lines = line.split("\n")
        first_line = block_lines[0]
        parts = first_line.split()
        if len(parts) < 6:
            continue
        tid, st, out, el = parts[0], parts[1], parts[2], parts[3]
        tm = parts[4]
        is_times_continuation = (
            len(parts) > 5 and re.match(r"^[\d./]+$", parts[5]) is not None
        )
        cmd_start_idx = 6 if is_times_continuation else 5
        # 从首行中截出命令起始位置，保留续行，得到完整原始命令
        pos = 0
        for i in range(cmd_start_idx):
            idx = first_line.find(parts[i], pos)
            if idx == -1:
                break
            pos = idx + len(parts[i])
        cmd_full = first_line[pos:].strip()
        if len(block_lines) > 1:
            cmd_full += "\n" + "\n".join(block_lines[1:])
        # 表格中显示为单行，避免 \ 换行破坏表格
        cmd_one_line = " ".join(cmd_full.replace("\\\n", " ").replace("\n", " ").split())
        cmd_short = trunc(cmd_one_line, MAXCMD)
        st = state_icons.get(st, st)
        if "/" in out:
            out = out.split("/")[-1]
        out = trunc(out, WOUT)
        display = (
            f"{trunc(tid, WID):<{WID}}{GAP}{trunc(st, WST):<{WST}}{GAP}"
            f"{out:<{WOUT}}{GAP}{trunc(el, WEL):<{WEL}}{GAP}"
            f"{trunc(tm, WTM):<{WTM}}{GAP}{cmd_short}"
        )
        rows.append((display, cmd_full, tid))

    return header, rows


def main() -> None:
    header, rows = run_tsp()

    try:
        import curses
    except ImportError:
        print(header)
        for _, cmd, _ in rows:
            print(cmd)
        return

    MARGIN = 2

    def draw(scr, state: dict) -> None:
        header, rows = state["header"], state["rows"]
        selected = state["selected"]
        curses.curs_set(0)
        scr.clear()
        h, w = scr.getmaxyx()
        x_start = MARGIN
        eff_w = max(1, w - 2 * MARGIN)
        y = 0
        scr.addstr(y, x_start, prefix_by_width(header, eff_w))
        y += 1
        for i, (display, _, _) in enumerate(rows):
            if y >= h - 1:
                break
            line = prefix_by_width(display, eff_w)
            if i == selected:
                scr.attron(curses.A_REVERSE)
                scr.addstr(y, x_start, line)
                scr.attroff(curses.A_REVERSE)
            else:
                scr.addstr(y, x_start, line)
            y += 1
        y += 1
        scr.addstr(y, x_start, "↑/↓ j/k=select  c=copy  Del=remove  p=refresh  q=quit"[: eff_w])
        y += 1
        scr.addstr(y, x_start, "━━━ Full command ━━━"[: eff_w])
        y += 2  # 空一行再显示命令
        if rows:
            cmd = rows[selected][1]
            # Full command 区：仅第一行左边距，后续行从列 0 开始，方便复制
            first_line = True
            for raw_line in cmd.split("\n"):
                wrapped = wrap_by_width(raw_line, eff_w)
                if not wrapped:
                    if y < h - 1:
                        y += 1  # 保留原始空行
                    continue
                for line in wrapped:
                    if y >= h - 1:
                        break
                    try:
                        x = x_start if first_line else 0
                        scr.addstr(y, x, line)
                        first_line = False
                    except curses.error:
                        pass
                    y += 1
                if y >= h - 1:
                    break
        else:
            try:
                scr.addstr(y, x_start, "(no tasks)"[: eff_w])
            except curses.error:
                pass
            y += 1
        msg = state.get("message", "")
        if msg and y < h - 1:
            try:
                scr.addstr(h - 1, x_start, msg[: eff_w])
            except curses.error:
                pass
        scr.refresh()

    def run_ui(scr) -> None:
        curses.cbreak()
        scr.keypad(True)
        state = {"header": header, "rows": rows, "selected": 0, "message": ""}
        while True:
            draw(scr, state)
            key = scr.getch()
            state["message"] = ""
            if key in (ord("q"), ord("Q"), 10, 13):
                break
            if key == curses.KEY_UP or key == ord("k"):
                if state["rows"]:
                    state["selected"] = max(0, state["selected"] - 1)
            elif key == curses.KEY_DOWN or key == ord("j"):
                if state["rows"]:
                    state["selected"] = min(len(state["rows"]) - 1, state["selected"] + 1)
            elif key in (ord("c"), ord("C")):
                if not state["rows"]:
                    continue
                cmd = state["rows"][state["selected"]][1]
                if copy_to_clipboard(cmd):
                    state["message"] = "Copied!"
                else:
                    state["message"] = "Copy failed (install xclip/wl-copy/xsel)"
            elif key in (ord("p"), ord("P")):
                state["header"], state["rows"] = run_tsp()
                state["selected"] = min(state["selected"], max(0, len(state["rows"]) - 1))
            elif key == curses.KEY_DC:
                # Delete key: kill if running (tsp -k), then remove (tsp -r)
                current_rows = state["rows"]
                if not current_rows:
                    continue
                tid = current_rows[state["selected"]][2]
                tsp = _tsp_path()
                try:
                    subprocess.run(
                        [tsp, "-k", tid],
                        capture_output=True,
                        timeout=5,
                    )
                    r = subprocess.run(
                        [tsp, "-r", tid],
                        capture_output=True,
                        text=True,
                        timeout=5,
                    )
                    if r.returncode == 0:
                        state["header"], state["rows"] = run_tsp()
                        state["message"] = "Removed"
                        state["selected"] = min(
                            state["selected"], max(0, len(state["rows"]) - 1)
                        )
                    else:
                        state["message"] = r.stderr.strip() or "Remove failed"
                except Exception as e:
                    state["message"] = str(e)[:40] if len(str(e)) > 40 else str(e)

    try:
        curses.wrapper(run_ui)
    except KeyboardInterrupt:
        pass
    except curses.error:
        print(header)
        for display, cmd, _ in rows:
            print(display)
        print("\n━━━ Full commands ━━━\n")
        for _, cmd, tid in rows:
            print(f"--- {tid} ---")
            print(cmd)
            print()
