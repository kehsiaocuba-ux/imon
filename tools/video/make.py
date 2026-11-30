#!/usr/bin/env python3
"""Render "imon command line - examples": a terminal on a dark background
with light text, typing the imon-cli commands of the guide and showing their
real outputs (captured from imon-cli runs, in outputs/; the addresses were
replaced by example ones).

    python3 tools/video/make.py packaging/video/imon-cli-examples.mp4 3.2.0

Needs Python 3 with Pillow, ffmpeg (libx264) and the DejaVu fonts.
"""
import os
import re
import subprocess
import sys

from PIL import Image, ImageDraw, ImageFont

W, H, FPS = 1280, 720, 20
BG = (13, 17, 23)
BAR = (22, 27, 34)
TEXT = (230, 237, 243)
MUTED = (139, 148, 158)
PROMPT = (63, 185, 80)
CMD = (121, 192, 255)
GOOD = (63, 185, 80)
BAD = (248, 81, 73)
WARN = (210, 153, 34)
ACCENT = (88, 166, 255)

MONO = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", 15)
MONO_B = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf", 15)
SANS = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 20)
SANS_M = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 17)
SANS_S = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 14)
TITLE = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 54)
SUB = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 26)

CW = MONO.getbbox("M")[2]  # character width
LH = 20
TOP = 76
LEFT = 24
COLS = (W - 2 * LEFT) // CW
ROWS = (H - TOP - 16) // LH
VERSION = sys.argv[2] if len(sys.argv) > 2 else "3.2.0"

D = os.path.join(os.path.dirname(os.path.abspath(__file__)), "outputs") + os.sep


def out(name):
    text = open(D + name + ".txt").read().rstrip("\n")
    text = text.replace("history -> {DATA}", "history -> ~/.config/imon")
    return text.replace("{REPORTS}{SEP}", "/home/you/imon reports/").replace("{REPORTS}", "/home/you/imon reports")


TOKENS = [
    (re.compile(r"\[UP\]|\bUP\b|\bOK\b"), GOOD),
    (re.compile(r"\[DOWN\]|\bDOWN\b|\bFAIL\b|HTTP 404"), BAD),
    (re.compile(r"\bINCONC(LUSIVE)?\b|NOT_MONITORED|NOT MONITORED|Not checked: imon was closed|imon was closed"), WARN),
]


def spans(line):
    """Colour spans of an output line: [(start, end, colour)]."""
    marks = []
    for rx, color in TOKENS:
        for m in rx.finditer(line):
            if not any(s < m.end() and m.start() < e for s, e, _ in marks):
                marks.append((m.start(), m.end(), color))
    return sorted(marks)


class Term:
    def __init__(self):
        self.lines = []  # (text, kind): kind "cmd", "out", "comment"
        self.caption = ""
        self.frames = 0

    def wrap(self, text, kind):
        if not text:
            return [("", kind)]
        parts = []
        while len(text) > COLS:
            parts.append((text[:COLS], kind))
            text = "  " + text[COLS:]
        parts.append((text, kind))
        return parts

    def add(self, text, kind="out"):
        self.lines.extend(self.wrap(text, kind))

    def render(self, cursor=False):
        img = Image.new("RGB", (W, H), BG)
        d = ImageDraw.Draw(img)
        d.rectangle([0, 0, W, 58], fill=BAR)
        right = "imon " + VERSION + " - command line examples"
        rw = d.textlength(right, font=SANS_S)
        font = SANS
        if d.textlength(self.caption, font=font) > W - 3 * LEFT - rw:
            font = SANS_M
        if d.textlength(self.caption, font=font) > W - 3 * LEFT - rw:
            rw = -LEFT  # no room: the caption only
        else:
            d.text((W - LEFT - rw, 22), right, font=SANS_S, fill=MUTED)
        d.text((LEFT, 16 if font is SANS else 19), self.caption, font=font, fill=TEXT)
        visible = self.lines[-ROWS:]
        for i, (text, kind) in enumerate(visible):
            y = TOP + i * LH
            if kind == "cmd":
                d.text((LEFT, y), "$", font=MONO_B, fill=PROMPT)
                x = LEFT + 2 * CW
                cmd, _, comment = text.partition("   #")
                d.text((x, y), cmd, font=MONO, fill=CMD)
                if comment:
                    d.text((x + len(cmd) * CW, y), "   #" + comment, font=MONO, fill=MUTED)
                end = x + len(text) * CW
            else:
                x = LEFT
                pos = 0
                for s, e, color in spans(text):
                    d.text((x + pos * CW, y), text[pos:s], font=MONO, fill=TEXT if kind == "out" else MUTED)
                    d.text((x + s * CW, y), text[s:e], font=MONO_B, fill=color)
                    pos = e
                d.text((x + pos * CW, y), text[pos:], font=MONO, fill=TEXT if kind == "out" else MUTED)
                end = x + len(text) * CW
            if cursor and i == len(visible) - 1:
                d.rectangle([end + 2, y + 2, end + 2 + CW - 2, y + LH - 2], fill=TEXT)
        return img


class Video:
    def __init__(self, path):
        self.term = Term()
        self.ff = subprocess.Popen(["ffmpeg", "-y", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{W}x{H}",
                                    "-r", str(FPS), "-i", "-", "-c:v", "libx264", "-preset", "medium", "-crf", "20",
                                    "-pix_fmt", "yuv420p", "-movflags", "+faststart", path], stdin=subprocess.PIPE)
        self.n = 0
        self.poster = None

    def frame(self, img, count=1):
        data = img.tobytes()
        for _ in range(count):
            self.ff.stdin.write(data)
            self.n += 1

    def hold(self, seconds, cursor=True):
        # a blinking cursor: half a second on, half a second off
        frames = int(seconds * FPS)
        on = self.term.render(cursor=cursor)
        off = self.term.render(cursor=False)
        for i in range(frames):
            self.frame(on if (i // (FPS // 2)) % 2 == 0 else off)

    def caption(self, text):
        self.term.caption = text

    def type(self, command, cps=28):
        t = self.term
        t.lines.append(("", "cmd"))
        step = max(1, round(cps / FPS))
        for i in range(0, len(command) + 1, step):
            t.lines[-1] = (command[:i], "cmd")
            self.frame(t.render(cursor=True))
        t.lines[-1] = (command, "cmd")
        if len(command) > COLS - 2:
            t.lines[-1:] = t.wrap(command, "cmd")
        self.hold(0.4)

    def show(self, text, lines_per_frame=3, pause_every=0, pause=0.0):
        lines = text.split("\n")
        for i, line in enumerate(lines):
            self.term.add(line)
            if (i + 1) % lines_per_frame == 0 or i == len(lines) - 1:
                self.frame(self.term.render())
            if pause_every and (i + 1) % pause_every == 0 and i < len(lines) - 1:
                self.hold(pause, cursor=False)

    def clear(self):
        self.term.lines = []

    def title(self, big, sub, lines, seconds):
        img = Image.new("RGB", (W, H), BG)
        d = ImageDraw.Draw(img)
        d.rectangle([0, 250, 10, 420], fill=ACCENT)
        d.text((80, 240), big, font=TITLE, fill=TEXT)
        d.text((82, 320), sub, font=SUB, fill=MUTED)
        for i, l in enumerate(lines):
            d.text((82, 400 + i * 34), l, font=SANS, fill=TEXT)
        if self.poster is None:
            self.poster = img
        self.frame(img, int(seconds * FPS))

    def close(self):
        self.ff.stdin.close()
        self.ff.wait()


def main(path):
    v = Video(path)
    v.title("imon command line", "Examples with their real output - imon-cli " + VERSION,
            ["Check, monitor, report, export, schedule and administer imon from a terminal.",
             "The same commands work on Windows (imon-cli.exe), macOS, Linux and Chromebooks."], 4)

    v.caption("1. Is the internet up? Are my websites up?  (exit code 0 ok, 1 a website is down, 2 the internet is down)")
    v.hold(0.8)
    v.type("imon-cli check --url https://www.example.com/ --url https://shop.example.com/")
    v.show(out("check"))
    v.type("echo $?")
    v.show("1")
    v.hold(3.5)

    v.clear()
    v.caption("2. Monitor without the app: check every 20 seconds and record the history")
    v.type("imon-cli watch --url https://www.example.com/ --url https://shop.example.com/ --interval 20")
    watch = out("watch").split("\n")
    v.show(watch[0])
    v.hold(0.8, cursor=False)
    for group in (watch[1:6], watch[6:7]):
        v.show("\n".join(group), lines_per_frame=1)
        v.hold(1.2, cursor=False)
    v.show("^C")
    v.caption("2. Stopped and started again later: the time it was not running is recorded, with the reason")
    v.type("imon-cli watch --interval 20 --quiet")
    v.show(out("watch2"))
    v.hold(4)

    v.clear()
    v.caption("3. The report of the last hour: the shares of UP / DOWN / INCONCLUSIVE checks come first")
    v.type("imon-cli report --period last-1h")
    v.show(out("status"))
    v.show("")
    v.show(out("report"))
    v.hold(7)

    v.clear()
    v.caption("4. Every check of the internet in that hour - the 3 missed while imon was closed are NOT MONITORED")
    v.type("imon-cli report --period last-1h --detail internet | tail -16")
    v.show(out("detail"))
    v.hold(7)

    v.clear()
    v.caption("5. Several results at once, any number of minutes, hours, days or weeks")
    v.type("imon-cli report --period last-3h --detail https://shop.example.com/ --result fail,not-monitored | tail -8")
    v.show(out("detail3"))
    v.hold(6)

    v.clear()
    v.caption("6. Export for spreadsheets and programs: the failed checks of a website (CSV)")
    v.type("imon-cli export checks --url https://shop.example.com/ --result fail")
    v.show(out("export"))
    v.type("imon-cli export checks --result not-monitored   # when imon could not check, and why")
    v.show("checked_at,url,kind,result,http_status,latency_ms,error,cycle,until\n"
           "2026-11-28T10:46:21+00:00,,imon,NOT_MONITORED,0,0.000,imon was closed,,2026-11-28T10:47:38+00:00")
    v.type("imon-cli report --period yesterday --pdf yesterday.pdf > /dev/null")
    v.show("imon: wrote yesterday.pdf")
    v.type("imon-cli report --period yesterday --email > /dev/null   # with the email settings of the app")
    v.show("imon: report emailed to boss@example.com")
    v.hold(5)

    v.clear()
    v.caption("7. Scheduled reports (created in the app with Schedule...): list them, run one now")
    v.type("imon-cli schedules")
    v.show(out("schedlist"), lines_per_frame=1)
    v.type('imon-cli schedules run "Daily report"')
    v.show(out("schedrun"))
    v.type("imon-cli schedules run-due   # for cron / Task Scheduler when the app does not run")
    v.hold(6)

    v.clear()
    v.caption("8. Administration: keep the history small, clear a website, read the guide")
    v.type("imon-cli forget --older-than 12mo")
    v.show("Deleted 14 day(s) of history older than 12 months (2025-11-29).")
    v.type("imon-cli forget --url https://shop.example.com/")
    v.show("Deleted 5 check(s) of 1 site(s):\n  https://shop.example.com/")
    v.type("imon-cli guide --pdf imon-guide.pdf")
    v.show("imon-cli: wrote the guide to imon-guide.pdf")
    v.type("imon-cli guide examples | head -6")
    v.show("Command line examples\n=====================\n\n(The outputs below are real; the addresses were replaced by example ones.)\n\n"
           "CHECK NOW - is the internet up? is my website up?")
    v.type("imon-cli version")
    v.show("imon " + VERSION)
    v.hold(5)

    v.title("More", "imon-cli <command> -h  ·  imon-cli guide", [
        "Windows: Help > General (F1), and imon-guide.pdf in the installation folder",
        "Chromebook / Linux / macOS: Menu > Help, and imon-guide.pdf",
        "https://github.com/kehsiaocuba-ux/imon"], 5)
    v.close()
    if v.poster is not None:
        v.poster.save(path.rsplit(".", 1)[0] + ".png")
    print(f"{path}: {v.n} frames, {v.n / FPS:.0f} s")


if __name__ == "__main__":
    main(sys.argv[1])
