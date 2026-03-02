"""
Interactive TUI for tsp output: table + arrow/j/k to select, show full command below.
With arguments, forwards to tsp.
"""
import os
import re
import subprocess
import sys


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
    if len(sys.argv) > 1:
        os.execvp("tsp", ["tsp"] + sys.argv[1:])
    main()


def trunc(s: str, w: int) -> str:
    if len(s) <= w:
        return s
    return s[: w - 3] + "..."


def run_tsp() -> tuple[str, list[tuple[str, str, str]]]:
    """Return (header_line, [(display_row, full_cmd, task_id), ...])."""
    r = subprocess.run(["tsp"], capture_output=True, text=True, timeout=30)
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

    for line in lines[1:]:
        parts = line.split()
        if len(parts) < 6:
            continue
        tid, st, out, el = parts[0], parts[1], parts[2], parts[3]
        tm = parts[4]
        is_times_continuation = (
            len(parts) > 5 and re.match(r"^[\d./]+$", parts[5]) is not None
        )
        cmd_start_idx = 6 if is_times_continuation else 5
        cmd_full = " ".join(parts[cmd_start_idx:])
        cmd_short = trunc(cmd_full, MAXCMD)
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
        scr.addstr(y, x_start, header[: eff_w])
        y += 1
        for i, (display, _, _) in enumerate(rows):
            if y >= h - 1:
                break
            line = display[: eff_w]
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
        y += 1
        if rows:
            cmd = rows[selected][1]
            # 去掉换行和控制字符，避免 curses 显示错乱
            cmd_display = " ".join(cmd.split())
            for i in range(0, len(cmd_display), eff_w):
                if y >= h - 1:
                    break
                chunk = cmd_display[i : i + eff_w]
                try:
                    scr.addstr(y, x_start, chunk)
                except curses.error:
                    pass
                y += 1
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
                try:
                    subprocess.run(
                        ["tsp", "-k", tid],
                        capture_output=True,
                        timeout=5,
                    )
                    r = subprocess.run(
                        ["tsp", "-r", tid],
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
        print("\n━━━ Full commands ━━━")
        for _, cmd, tid in rows:
            print(f"--- {tid} ---")
            print(cmd)
            print()
