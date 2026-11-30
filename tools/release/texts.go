package main

// bundleID identifies imon in macOS code signatures.
const bundleID = "io.github.kehsiaocuba-ux.imon"

const readmeWindows = `imon @VERSION@ for Windows
==========================

imon checks your internet connection and your websites around the clock and
shows the results in its window.

START
  Double-click imon.exe (the installer imon-@VERSION@-windows-setup.exe adds
  it to the Start menu). The imon window opens and the first check starts.
  imon lives in the notification area, next to the clock: closing the window
  keeps it monitoring; click its icon to open the window again, right-click
  it to exit (stop monitoring). Options > "Start imon when Windows starts"
  starts it in the background when you sign in.

UPDATING
  Run the new imon-<version>-windows-setup.exe. When imon is installed, Setup
  asks what to do: upgrade (or repair), change the options (start with
  Windows, desktop shortcut, command line) or uninstall. A running imon is
  closed first and started again at the end; your data is kept.

FIRST START: "Windows protected your PC"
  imon is free and not signed with a paid certificate, so Windows SmartScreen
  may warn you the first time. Click "More info", then "Run anyway".
  If you downloaded the zip file, extract it first (right-click > Extract All)
  and run imon.exe from the extracted folder.

YOUR DATA
  Everything is kept in plain JSON files in %AppData%\imon
  (menu File > Open data folder):
    sites.json                your websites and reference sites
    settings.json             check interval, timeout, days of history to keep,
                              blocked_counts_as_down (see below), email settings
    history\YYYY-MM-DD.jsonl  every check, one file per day, and the periods
                              imon could not monitor (with the reason)
    speedtests.jsonl          speed test results
  Deleting imon.exe keeps that folder; delete it to remove your data too.

SAVING AND SHARING
  Reports tab: "Email report...", "Save report CSV...", "Save report PDF...";
  the list of checks of the selected row: "Email...", "Save as CSV/PDF...".
  Incidents tab: "Email...", "Save as CSV..." / "Save as PDF...".
  Recent checks tab: filter by period, address, result and error (Result:
  tick one or more of OK, FAIL, INCONCLUSIVE, NOT MONITORED); "Email...",
  "Save as CSV..." (every matching row) / "Save as PDF..." follow the
  filters. "Schedule..." makes them by themselves, every N minutes, hours,
  days, weeks or months, for the last N minutes to years or any dates.
  PDF files are for reading and sharing; CSV files open in Excel and are easy
  to process with scripts (times in UTC, ISO 8601).

EMAIL REPORTS
  Menu File > Email settings...: choose your email ("Use Gmail", "Use
  Outlook.com / Hotmail", "Use Yahoo Mail", iCloud, AOL, Zoho, Proton, GMX,
  ...). Gmail and Outlook: click "Sign in with Google / Microsoft" and allow
  imon to send email (imon can only send; it cannot read your mail). Other
  services: imon shows how to create an app password, step by step.
  "Other email or my own mail server (advanced)" has every SMTP setting.
  Then the addresses that receive the reports, and optionally an automatic
  report every day (yesterday) or every Monday (last week). "Send test email"
  checks everything. Passwords and sign-ins are stored encrypted for your
  Windows account. imon must be running to send the automatic report; a
  missed report is sent the next time imon runs.
  Gmail, Yahoo and AOL need an app password (16 letters), not your normal
  password; after a few refused passwords Yahoo blocks other apps for about
  an hour (error AUTH005). imon never retries a refused password by itself.

CHECK EVERY / NOT MONITORED
  "Check every" takes a number and seconds, minutes or hours (5 minutes by
  default). imon refuses intervals so short that checks would overlap and
  never forces late checks. When imon cannot monitor - closed or being
  updated, computer off, asleep or restarted, no network, a firewall or
  antivirus blocking it, computer too busy - it records that period with its
  reason as NOT MONITORED and leaves it out of the reports. The checks that
  were due meanwhile are MISSED checks: listed as INCONCLUSIVE with the
  reason, and every report starts with the shares of UP / DOWN /
  INCONCLUSIVE checks of the period.

HELP
  Help > General (or F1) is the complete guide: running and administering
  imon and imon-cli, with examples and their output ("imon-cli guide" prints
  it in a terminal). imon-guide.pdf is the same guide as a PDF with a table
  of contents, and imon-cli-examples.mp4 a video of the command line.

SCHEDULED REPORTS, CHECK EVERY, KEEP HISTORY
  "Schedule..." next to "Email..." makes the report, the checks of a row,
  the incidents or the recent checks by themselves (every hour, day, week or
  month), emailed and / or saved in a folder (File > Scheduled reports...).
  Your websites > "Check every...": a website on its own schedule (every
  hour, for example); the internet keeps its own ("Check the internet
  every"). Options > "Keep history...": delete the history older than N
  months or years automatically.

NOTIFICATIONS
  imon tells you when the internet or one of your websites goes down or
  comes back (Options > "Notify me when the internet or a website goes down").

SLOW COMPUTER?
  imon uses only one processor core and a lower priority than your other
  programs, so the mouse and your work never wait for it (menu Options).

CLEARING THE STATISTICS OF A WEBSITE
  Select the site and click "Clear history..." to delete its recorded checks
  (it stays monitored). "Remove..." asks whether to delete its history too.
  File > Delete history of removed sites... cleans up old sites in one go.
  Deleting cannot be undone.

SITES THAT BLOCK AUTOMATED CHECKS
  Some sites answer 401/403/429 to programs although they work in a browser.
  imon checks like a browser does, and when a site still refuses it is shown
  as up with the note "blocks bots" (the site is online). Set
  "blocked_counts_as_down": true in settings.json to count it as down.

COMMAND LINE (optional)
  imon-cli.exe offers check, watch, report, export, forget and speed for
  scripts:
      imon-cli.exe --help
      imon-cli.exe export checks --output checks.csv
      imon-cli.exe report --period yesterday --email

Requires Windows 10 or 11 (64-bit).
License: MIT, see LICENSE.txt. Source: https://github.com/kehsiaocuba-ux/imon
`

const readmeMacCLI = `imon @VERSION@ command line for macOS
=====================================

The imon app for macOS (menu bar icon) is imon-@VERSION@-macos.dmg. This
archive is the command line (Intel and Apple silicon):

  ./imon-cli --help
  ./imon-cli guide              (the complete guide, with examples)
  ./imon-cli check --url https://example.com
  ./imon-cli watch --url https://example.com --interval 300
  ./imon-cli report --period last-7d
  ./imon-cli report --period last-3mo
  ./imon-cli report --period last-90min --detail internet --result down,not-monitored
  ./imon-cli export checks --result fail --url https://example.com
  ./imon-cli export checks --output checks.csv
  ./imon-cli export incidents --format pdf --output incidents.pdf
  ./imon-cli forget --url https://old.example.com

If macOS says it cannot verify imon-cli, run once in Terminal:
  xattr -d com.apple.quarantine imon-cli

Data (plain JSON files): ~/Library/Application Support/imon
License: MIT, see LICENSE. Source: https://github.com/kehsiaocuba-ux/imon
`

const readmeLinux = `imon @VERSION@ for Chromebooks and Linux
========================================

imon checks your internet connection and your websites around the clock. On
a Chromebook (and on Linux) imon runs in the background and shows its window
in the web browser (Chrome); you can install that window as an app.

CHROMEBOOK
  1. Turn on Linux once: Settings > About ChromeOS > Developers > Linux
     development environment > Set up (older ChromeOS: Settings > Advanced >
     Developers). It takes a few minutes.
  2. Download imon_@VERSION@_amd64.deb (Intel / AMD Chromebooks) or
     imon_@VERSION@_arm64.deb (ARM, e.g. MediaTek; older ARM models: _armhf).
     Not sure? In the Linux terminal type: dpkg --print-architecture
  3. Open the Files app, double-click the .deb, click "Install".
  4. Open imon from the launcher (Linux apps). The imon window opens in Chrome;
     to give it its own window: Chrome menu > Cast, save and share > Install
     page as app (or "Install imon" in the address bar).
  imon keeps monitoring when the window is closed, and starts again by itself
  when Linux starts (turn this off in imon's Menu). Linux starts when you open
  imon or any Linux app after turning the Chromebook on. Menu > Stop imon stops
  monitoring.
  If the window does not open: Settings > About ChromeOS > Developers > Linux
  development environment > Port forwarding, add the port shown by
  "imon status" (usually 8008); or open http://penguin.linux.test:8008.

LINUX (Debian, Ubuntu...)
  sudo apt install ./imon_@VERSION@_amd64.deb     then start imon from the menu
  or, without installing:  ./imon  (from the .tar.gz archive)

COMMANDS
  imon            open the window (starts imon if needed)
  imon status     is imon running? the address of its window
  imon stop       stop imon
  imon-cli --help the command line (check, watch, report, export, forget, speed)
  imon guide      the complete guide (also in the window: Menu > Help, or F1;
                  as PDF: /usr/share/doc/imon/imon-guide.pdf, with the video
                  imon-cli-examples.mp4)

Alerts: imon tells you when the internet or a website goes down or comes
back (system notifications with notify-send, and in the imon window).

Data (plain JSON files): ~/.config/imon
License: MIT, see LICENSE. Source: https://github.com/kehsiaocuba-ux/imon
`
