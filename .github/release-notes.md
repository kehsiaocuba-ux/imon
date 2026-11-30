## Download

| Your computer | Download |
|---|---|
| **Windows 10 / 11** | `imon-@VERSION@-windows-setup.exe` (installer) or `imon-@VERSION@-windows-x64.zip` (no installation) |
| Windows on ARM | the installer above, or `imon-@VERSION@-windows-arm64.zip` |
| **Chromebook** (Intel / AMD) | `imon_@VERSION@_amd64.deb` - turn on Linux (Settings > About ChromeOS > Developers), then double-click the file in Files |
| **Chromebook** (ARM, e.g. MediaTek) | `imon_@VERSION@_arm64.deb` (older ARM models: `imon_@VERSION@_armhf.deb`) |
| Linux (Debian, Ubuntu...) | the same `.deb` files, or `imon-@VERSION@-linux-x64.tar.gz` / `-arm64` / `-armhf` |
| **macOS 12+** (Intel / Apple silicon) | `imon-@VERSION@-macos.dmg` - open it, drag imon to Applications (or `imon-@VERSION@-macos-app.zip`) |
| macOS command line | `imon-cli-@VERSION@-macos.tar.gz` |

imon for Windows is a regular desktop application: nothing else to install,
no web server, no browser. Your data is kept in plain JSON files in
`%AppData%\imon` (menu **File > Open data folder**). On a Chromebook imon
runs in the Linux environment and shows its window in Chrome (installable as
an app); the data is in `~/.config/imon`.

New in 3.2: **scheduled reports on any schedule and for any period** -
repeat every *N* minutes, hours, days, weeks or months from the first run
you choose (every 4 hours, every 2 weeks...; the dialog shows the next
runs), for the last *N* minutes, hours, days, weeks, months or years, or
from one date to another (or to the time it runs); the **Result filters**
of Recent checks and of the Reports lists are drop-down lists with **check
boxes**: tick one or more of OK, FAIL, INCONCLUSIVE and **NOT MONITORED**
(INCONCLUSIVE now lists only checks that were made; the checks and periods
imon missed are NOT MONITORED); reports for the **last N minutes or weeks**
too; `imon-cli ... --result fail,not-monitored`.

New in 3.1: **each website on its own schedule** (the internet every 5
minutes, a website every hour, for example); **scheduled reports** - the
report, the checks of a category, the incidents or the recent checks made by
themselves every hour / day / week / month, emailed with your subject and /
or saved as PDF / CSV with names that include the period; **keep history**
for *N* months or years (older days deleted automatically, so imon stays
fast); the guide as a **PDF with a table of contents** and a **video** of the
command line, installed with imon; **missed checks** - every check that was due but not made
(imon closed, the computer off or asleep, no network...) is listed with its
reason (NOT MONITORED since 3.2), and every report starts with the shares of
**UP / DOWN / INCONCLUSIVE** checks of the period, so you see at once how
much of it was really monitored; a complete **guide** (Windows: Help >
General or F1; Chromebook / Mac: Menu > Help; `imon-cli guide`) explains how
to run and administer the app and the command line, with examples and their
output.

New in 3.0: imon records **when it could not monitor and why** - imon
closed or being updated, the computer off, asleep or restarted, no network,
a firewall or antivirus blocking the checks, a computer too busy - and
leaves those periods out of the reports instead of guessing; **Recent
checks** can be filtered by period, address, result and error (email, CSV
and PDF follow the filters); reports for the **last N hours, days, months or
years**; **Check every** any number of seconds, minutes or hours (5 minutes
by default, never so often that checks overlap); the Windows installer
**detects an installed imon** and offers to upgrade, change the options or
uninstall, closing imon before and starting it again after.

Highlights: imon runs in the background with a status icon - Windows
**notification area** (the installer can start it when you sign in), macOS
**menu bar** - and **notifications** when the internet or a website goes down
or comes back; **Chromebook** version; **email reports** set up with "Use
Gmail / Outlook / Yahoo..." (sign in with Google or Microsoft, or guided app
passwords), on demand or automatically every day / every Monday; reports,
incidents and every check as **PDF and CSV**, also by email; **Clear history** of any
website; light on slow computers (one processor core, low priority);
websites that block automated checks are no longer reported as down.

## First start on Windows

imon is free and its downloads are not signed with a paid certificate, so
Windows may show **"Windows protected your PC"** the first time: click
**More info**, then **Run anyway**. imon then opens its window and starts
checking. Closing the window keeps imon monitoring in the notification area
(next to the clock); right-click its icon to exit.

## First start on macOS

imon is free and not notarized by Apple: the first time, macOS says it
cannot check it. Click **Done**, then **System Settings > Privacy & Security >
Open Anyway** (macOS 14 and older: right-click imon > **Open**). The imon
icon appears in the menu bar, top right.

Verify downloads with `SHA256SUMS.txt`.
