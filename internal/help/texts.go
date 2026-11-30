// The texts of the guide; help.go puts them together for each platform.

package help

const general = `imon - Internet & website availability monitor
==============================================

imon checks your internet connection and your websites on a schedule (every
5 minutes unless you choose otherwise), records every check, and tells you
when something goes down or comes back. Everything stays on this computer,
in plain JSON files ({DATA}).

TWO WAYS TO USE IMON (they share the same data and can be mixed)

  1. The app - a window with tabs, and a small icon that shows the state
     at a glance (green: all good, amber: one of your websites is down,
     red: the internet is down).
     {APPWHERE}
     See "Starting and stopping" and "The window".

  2. The command line - {CLI} - for scripts, servers, scheduled reports,
     exports and quick checks in a terminal. For example:

{P}{CLI} check --url https://www.example.com
{P}{CLI} report --period last-24h
{P}{CLI} export checks --period yesterday --result fail --output fails.csv

     See "Command line" and "Command line examples".

HOW IMON DECIDES

  * Reference sites (Google, Cloudflare and Microsoft unless you change
    them) tell whether the INTERNET is UP: at least one of them must answer.
  * Your websites are OK or FAIL. A failure while the internet is DOWN tells
    nothing about the website: it is INCONCLUSIVE, never counted as downtime.
  * A check that was due but was not made - imon was closed, the computer was
    off or asleep, there was no network, a firewall blocked imon... - is a
    missed check: NOT MONITORED, listed with its reason.
  * Every report starts with the shares of UP / DOWN / INCONCLUSIVE checks of
    the period (the NOT MONITORED ones count as inconclusive), so you always
    know how much of it was really monitored:

    Internet checks: UP 62.50% · DOWN 0.00% · INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)

QUICK START

  1. Start imon. The first check runs at once.
  2. "Your websites" tab: type an address (https://www.example.com) and
     click "Add website".
  3. Leave imon running:
     {KEEP}
  4. "Reports" tab: choose a period, read the figures, click a row to see
     every check of it; save as PDF / CSV or email it.

THE GUIDE AS PDF, AND A VIDEO
  {GUIDEWHERE}

THE OTHER TOPICS

  Starting and stopping      run, close, start automatically, switches
  The window                 every tab, button and menu
  Checks and missed checks   the interval, missed checks, periods not monitored
  Reports and exports        periods, filters, PDF / CSV columns
  Email                      sending reports, automatic reports
  Scheduled reports          reports and lists made, emailed or saved by themselves
  Command line               every command and option of {CLI}
  Command line examples      real examples with their output
  Administration             data files, settings, keeping the history small,
                             backups, installation, running imon on a server
  Troubleshooting            common problems and what to do
`

const startWindows = `Starting and stopping (Windows)
===============================

START IMON
  Start menu > imon (or the desktop shortcut). The window opens and the
  first check starts at once. Opening imon again while it runs brings its
  window to the front: there is only ever one imon.

THE ICON NEXT TO THE CLOCK (notification area)
  imon lives there while it runs (Windows may put it behind the ^ arrow:
  drag it next to the clock to always see it).
  * Closing the window (X) only hides it: monitoring goes on.
  * Click the icon to open the window again.
  * Right-click the icon: Open imon, Check all now, Start imon when Windows
    starts, Notify me when the internet or a website goes down, Exit imon.

STOP IMON
  File > Exit imon (stop monitoring), or "Exit imon" in the icon's menu.
  imon records that it was closed: the time until it runs again is "not
  monitored" and the checks due meanwhile are missed checks (INCONCLUSIVE,
  reason "imon was closed"). Leave imon running to keep the record complete.

START WITH WINDOWS
  Options > Start imon when Windows starts (the installer sets it too):
  imon starts in the background when you sign in - only the icon, no window.

SWITCHES OF imon.exe (Command Prompt or a shortcut)
  imon.exe                       open the window (or bring the running imon
                                 to the front)
  imon.exe --background          start with only the icon (used at sign-in)
  imon.exe --quit                close the running imon (the installer uses
                                 it: recorded as "imon was being updated")
  imon.exe --quit --uninstall    the same, for the uninstaller

  Example:
    > "%LocalAppData%\Programs\imon\imon.exe" --quit
  (An installation "for all users" is in C:\Program Files\imon.)

WHAT WINDOWS TELLS IMON
  When the computer goes to sleep, wakes up, shuts down, restarts or you
  sign out, Windows tells imon, which records it with the reason. A power
  cut cannot be recorded: imon notices it the next time it starts ("the
  computer was turned off or restarted").
`

const startMac = `Starting and stopping (macOS)
=============================

START IMON
  Open imon from Applications. Its icon appears in the menu bar (top right
  of the screen) and its window opens in your web browser (Safari: File >
  Add to Dock gives it a window and a Dock icon of its own).

THE MENU BAR ICON
  Its menu shows the state and has Open imon, Check all now, Start imon at
  login, Notify me when the internet or a website goes down, and Quit imon
  (stop monitoring). Closing the browser window does not stop monitoring.

STOP IMON
  Quit imon in the menu bar, or "Stop imon" in the window's Menu. imon
  records why it stopped: the time until it runs again is "not monitored"
  and the checks due meanwhile are missed checks (INCONCLUSIVE).

START AT LOGIN
  "Start imon at login" in the menu bar icon (a LaunchAgent in
  ~/Library/LaunchAgents).

IN A TERMINAL
  The app is also a command:
{P}/Applications/imon.app/Contents/MacOS/imon            open the window (starts imon if needed)
{P}/Applications/imon.app/Contents/MacOS/imon status     is imon running? the address of its window
{P}/Applications/imon.app/Contents/MacOS/imon stop       stop imon
{P}/Applications/imon.app/Contents/MacOS/imon serve      run imon in the foreground (Ctrl+C stops it)

  Example:
{P}/Applications/imon.app/Contents/MacOS/imon status
    imon runs (process 4821) since 2026-11-28 09:12:40.
    Window: http://localhost:8008/?key=...

SLEEP
  When the Mac sleeps imon is frozen; when it wakes up imon sees that its
  clock jumped and records the time asleep as not monitored.
`

const startLinux = `Starting and stopping (Chromebook and Linux)
============================================

START IMON
  Chromebook: open imon from the launcher (Linux apps). Linux: from the
  applications menu, or type imon in a terminal. imon starts in the
  background and its window opens in the web browser (Chrome: menu > Cast,
  save and share > Install page as app, for a window of its own).

IN A TERMINAL
{P}imon              open the window (starts imon in the background if needed)
{P}imon status       is imon running? the address of its window
{P}imon stop         stop imon (monitoring stops)
{P}imon serve        run imon in the foreground (Ctrl+C stops it)
{P}imon --no-browser print the address of the window instead of opening it

  Example:
{P}imon status
    imon runs (process 2317) since 2026-11-28 09:12:40.
    Window: http://localhost:8008/?key=...
{P}imon stop
    imon is stopped.

STOP IMON
  Menu > Stop imon in the window, or imon stop. imon records why it stopped
  ("imon was closed"; "stopped by the system" when Linux shuts down): the
  time until it runs again is "not monitored" and the checks due meanwhile
  are missed checks (INCONCLUSIVE).

START AUTOMATICALLY
  imon starts again by itself when Linux starts (a systemd user service,
  imon.service; on a Chromebook it is switched on the first time). Switch it
  off in the window's Menu, or:
{P}systemctl --user disable imon.service
{P}systemctl --user status imon.service
  On a Chromebook, Linux starts when you open imon or any Linux app after
  turning the Chromebook on.
`

const window = `The window
==========

TOP
  "Internet is UP / DOWN", the reachable reference sites and the last check;
  the latest internet speed; Check all now; Test internet speed; Check the
  internet every (a number and seconds / minutes / hours - see "Checks and
  missed checks").

YOUR WEBSITES
  Type an address and click "Add website" (example.com becomes
  https://example.com). Per site: state, uptime, checks, inconclusive checks,
  average latency, incidents, last status and last check.
  Check now - Change address... - Check every... (how often this website is
  checked: with the internet, or its own interval, e.g. every hour; "Use
  this for every website") - Clear history... (delete its checks: its
  statistics start again from zero) - Remove... (stop monitoring it, keeping
  or deleting its history). Double-click a site to check it now. The last
  column shows how often each website is checked.

REFERENCE SITES
  The sites that decide whether the internet is up. Keep at least three
  highly available sites (a warning appears below three); the last one
  cannot be removed.

REPORTS
  Period: Last 24 hours, Today, Yesterday, Last 30 days, Last ... minutes /
  hours / days / weeks / months / years (type the number), All time, From
  ... to ...
  At the top: the shares of UP / DOWN / INCONCLUSIVE checks (the NOT
  MONITORED ones included), the time without incidents, incidents vs.
  measures without incidents, and the time not monitored with its reasons.
  One row per category (the internet, each reference site, each website).
  Select a row to list every check of it - the missed ones too - newest
  first. Result: a list with a check box left of each result - tick one or
  more: OK, FAIL, INCONCLUSIVE, NOT MONITORED (UP, DOWN, NOT MONITORED for
  the internet); "All checks" (or nothing ticked) shows every check.
  Email report... / Save CSV... / Save PDF... / Schedule... for the report;
  Email... / Save as CSV... / Save as PDF... / Schedule... for the list of
  checks (see "Scheduled reports").

INCIDENTS
  Every outage of your websites: start, last failed check, failed checks,
  error, ongoing or resolved. Email... / Save as CSV... / Save as PDF... /
  Schedule...

RECENT CHECKS
  Every check and every period imon could not monitor, newest first.
  Filters: Period, Address, Result, Error (the errors found in that period);
  Show all clears them. Result has a check box left of each result - tick
  one or more: OK, FAIL, INCONCLUSIVE (checks made that tell nothing: the
  internet was down, this computer blocked them), NOT MONITORED (the periods
  imon could not check); "All results" (or nothing ticked) shows every row.
  Keyboard: Space opens the list, Tab moves, Space ticks, Escape closes.
  Email... / Save as CSV... / Save as PDF... / Schedule... use the filters.

MENUS{MENUS}

Every list has « First / ‹ Previous / Next › / Last » and 25, 50 or 100 rows
per page. Times are those of your computer; "Today" and "Yesterday" start at
your local midnight.
`

const menusWindows = `
  File: Email settings..., Scheduled reports..., Delete history of removed
  sites..., Open data folder, Close window (imon keeps monitoring), Exit
  imon (stop monitoring).
  Options: Start imon when Windows starts, Notify me when the internet or a
  website goes down, Keep history... (delete old history automatically),
  Use only one processor core.
  Help: General (this guide, F1), The guide as PDF, Video: the command line
  examples, imon on GitHub, About imon.`

const menusOther = `
  Menu: Help (this guide, F1; "The guide as PDF" and "Video: the command
  line" in it), Email settings...,
  Scheduled reports..., Keep history... (delete old history automatically),
  Delete history of removed sites..., Notify me when the internet or a
  website goes down, Use only one processor core, Start imon when Linux
  starts (Chromebook / Linux), About imon, Stop imon.`

const checks = `Checks and missed checks
========================

CHECK EVERY - THE INTERNET AND EACH WEBSITE
  "Check the internet every" (top of the window) is how often the reference
  sites are checked: a number and a unit (seconds, minutes or hours), every
  5 minutes by default, at least once a day. Each website is checked with the
  internet, or on its own schedule: Your websites > Check every... (every
  hour, for example). Whenever a website is checked, the reference sites are
  checked with it, so its failures can always be told from internet outages. Checking every site takes time (each check
  waits up to 5 seconds for an answer), so imon refuses an interval shorter
  than is safe on this computer: at least 10 seconds, twice the time-out,
  and half again as long as the last check of every site took. It tells you
  the minimum when you type less.
  Typing: the new value is saved when you leave the box or press Enter; the
  arrows and the unit list save it at once. Missed checks (below) follow the
  interval of each website.

A CHECK
  All reference sites and all your websites are checked together (a
  "cycle"). Each answer is OK (the site answered; 401/403/406/429 "blocks
  bots" counts as OK) or FAIL (no answer, time-out, certificate error, 404,
  500, 503...). A check refused by this computer itself (a firewall or an
  antivirus) is INCONCLUSIVE, not a failure of the site.

MISSED CHECKS
  imon expects a check every interval. A check that did not come within half
  an interval after it was due is MISSED: it is listed as NOT MONITORED with
  the reason ("Not checked: imon was closed") in the lists of checks of the
  reports, counted as inconclusive in the shares at the top of the reports,
  and left out of the uptime. Example: checks every 5 minutes, imon closed at
  16:54 and opened again at 17:14 - the checks of 16:59, 17:04 and 17:09 are
  missed:

    2026-11-28 17:14:02  UP
    2026-11-28 17:09:02  NOT MONITORED  Not checked: imon was closed
    2026-11-28 17:04:02  NOT MONITORED  Not checked: imon was closed
    2026-11-28 16:59:02  NOT MONITORED  Not checked: imon was closed
    2026-11-28 16:54:02  UP

  and the report of the day starts with, for example:

    Internet checks: UP 98.96% · DOWN 0.00% · INCONCLUSIVE 1.04% of 288 checks due (3 NOT MONITORED: imon was not checking)

  The Result filters keep them apart: INCONCLUSIVE lists the checks made
  that tell nothing about a site, NOT MONITORED the checks (and periods)
  imon missed; tick both to see both.

NOT MONITORED
  Besides the missed checks, imon records each period it could not monitor,
  with its reason (Recent checks, Result: NOT MONITORED; the end of the
  report PDF):
    imon was closed / was being updated or reinstalled / was uninstalled
    The computer was shut down or restarted / The user signed out
    imon was stopped by the system (shutdown, restart or sign-out)
    The computer was turned off or restarted (a power cut, a forced shutdown
      or a system failure: imon could not record it)
    imon was not running (it was ended without being closed, or it failed)
    The computer was asleep (sleep or hibernation)
    imon could not check on time (the computer was too busy)
    The computer was not connected to any network
    A security program on this computer blocked imon's connections
  imon never forces late checks to catch up: it waits for the next one.
`

const reports = `Reports and exports
===================

THE TWO MEASURES
  1. Time without incidents (%) - time-based: each conclusive check's state
     holds until the next one; periods not monitored are left out.
  2. Incidents / measures without incidents - the outages next to the number
     of successful checks (and per 1000 OK checks).
  Above them, the shares of the checks: UP / DOWN / INCONCLUSIVE (the NOT
  MONITORED ones - missed checks - included) of all the checks that were
  due in the period.

PERIODS
  Last 24 hours, Today, Yesterday, Last 30 days, Last ... minutes / hours /
  days / weeks / months / years (any number: the last 3 days, the last 90
  minutes, the last 2 weeks...), All time, or From ... to ... (two dates and
  times). The command line takes the same: --period last-90min, last-3d,
  last-2w... or --since / --until.

FILTERS OF THE LISTS OF CHECKS
  Result: tick one or more - OK, FAIL, INCONCLUSIVE, NOT MONITORED (UP, DOWN,
  NOT MONITORED for the internet). Emails, files and schedules made from a
  list use its filters. Command line: --result fail,not-monitored.

PDF AND CSV
  PDF files are for reading, printing and sharing (times of this computer).
  CSV files are for spreadsheets and programs: comma-separated, UTF-8, one
  header line, times in UTC (ISO 8601), no thousands separators.

  Recent checks > Save as CSV:
    checked_at, url, kind, result, http_status, latency_ms, error, cycle, until
    result: OK, FAIL, INCONCLUSIVE or NOT_MONITORED (a period imon could not
    check: checked_at is its start, until its end, error its reason)
  Incidents > Save as CSV:
    url, started_at, last_failed_at, status, failed_checks, error
  Reports > Save report CSV: one row per category, with
    ..., incidents_per_1000_ok, first_checked_at, last_checked_at,
    not_monitored_seconds, missed_checks
  Reports > list of checks > Save as CSV: every check of the row and filter,
    the missed ones included (result NOT_MONITORED, "Not checked: <reason>").

  A PDF of checks holds the newest 5,000 rows; the CSV always has all of
  them (a long history is saved in the background).
`

const email = `Email
=====

SET UP
  {EMAILMENU} asks "Which email do you use?": Use Gmail, Use
  Outlook.com / Hotmail, Use Microsoft 365, Use Yahoo Mail, iCloud, AOL,
  Zoho, Yandex, Fastmail, AT&T, GMX, mail.com, WEB.DE, Xfinity, Proton Mail
  (through Proton Mail Bridge), or "Other email or my own mail server
  (advanced)". Gmail and Outlook: "Sign in with Google / Microsoft" (imon can
  only send; it never sees your password) or an app password; the others: an
  app password, with the steps. Then the addresses that receive the reports,
  "Send test email", Save.

SEND
  Email report... (Reports), Email... next to a list of checks (with its
  filter), Email... on Incidents and on Recent checks (with its filters).
  Each asks "Send to" (your usual recipients are filled in).

AUTOMATIC REPORTS
  Every day (yesterday's report) or every Monday (last week's report), at the
  hour you choose, with the PDF and CSV attached. imon must be running; a
  missed report is sent the next time it runs. From the command line:
{P}{CLI} report --period yesterday --email

IF SENDING FAILS
  imon explains the error. Gmail, Yahoo and AOL need an app password (16
  letters), not your normal password. A refused password is never retried by
  itself (mail services block accounts after a few refusals).
`

const schedules = `Scheduled reports
=================

Reports, lists of checks and incidents imon makes by itself, on a schedule,
and emails to the people you choose (with your subject) and / or saves as
PDF / CSV files in a folder (with the name you choose).

CREATE ONE
  Schedule... next to Email... :
    Reports tab, top     the report (the figures of every category)
    Reports tab, list    the checks of the selected row, with its filter
    Incidents tab        the incidents of your websites
    Recent checks tab    the recent checks, with the filters shown
  The dialog starts with what is shown (the period, the filters):
    Name        how it is listed (it follows the repeat - "Every 4 hours:
                the report" - until you type another one)
    Period      Yesterday, Today (so far), Last hour, Last 24 hours, Last
                week (Monday to Sunday), This week (so far), Last 7 days, Last
                month, This month (so far), Last 30 days, All time - worked
                out each time it runs (the dialog tells what each run covers)
                Last ... - any number of minutes, hours, days, weeks, months
                or years before each run (Last 3 days, Last 90 minutes...)
                From ... to ... - two dates and times, the same period every
                time; tick "the time it runs" to go from a date to each run
    Repeat every  a number and minutes, hours, days, weeks or months (every
                4 hours, every 2 weeks, every 3 months...; at least every
                5 minutes), and the first run (a date and time): the next
                runs follow from it and keep its time of day (every day at
                08:00, every 2 weeks on Monday at 07:30, every month on the
                31st - the last day of shorter months). "Next runs" shows
                the next three.
    Files       PDF and CSV, PDF, or CSV
    Email them  To (one or more addresses) and Subject
    Save them in a folder   Folder, File name, and "Replace a file with the
                same name" (otherwise " (2)", " (3)"... is added)
  Save, or Save and run now (makes it at once, then on its schedule).
  Schedules made with version 3.1.0 (every hour / day / Monday / month) keep
  running as they were; Edit... shows them with "Repeat every".

NAMES AND SUBJECTS
  These words are replaced each time it runs:
    {name}    the name of the schedule
    {what}    report, checks-example.com, incidents, recent-checks (in a
              subject: report, checks of https://example.com...)
    {period}  Yesterday, Last 3 days, 2026-11-01 00.00 to 2026-11-29 08.00...
    {from}    the start of the period: 2026-11-27, or 2026-11-27 08.00
    {to}      the end of the period
    {date}    the day it runs: 2026-11-28
    {time}    the time it runs: 08.00
  Default file name: imon-{what}-{from}-to-{to}, for example
    imon-report-2026-11-27-to-2026-11-28.pdf
  so the files of different periods never replace each other. A name
  without dates (imon-report) and "Replace a file with the same name" keeps
  one file, always the latest.

THE LIST
  {SCHEDMENU} lists every schedule, when it runs
  next and what happened the last time: Edit..., Run now, Pause / resume,
  Delete.

WHEN imon IS NOT RUNNING
  imon must be running at the scheduled time; a run it missed is made the
  next time it runs (once, for the latest period). On a server without the
  app, the command line runs them:
{P}{CLI} schedules                      # list them
{P}{CLI} schedules run "Daily report"   # run one now
{P}{CLI} schedules run-due              # run those due (cron / Task Scheduler)

LIMITS
  A PDF of checks holds the newest 5,000 rows; a CSV saved in a folder has
  every row; a CSV sent by email the newest 50,000.
`

const cliTopic = `Command line ({CLI})
{UNDERLINE}

{CLIWHERE}

  {CLI} <command> [options]

COMMANDS
  check     check now and print the result (nothing is saved unless --record)
  watch     monitor on an interval and record history, like the app
            (Ctrl+C stops it)
  report    availability report of a period from the recorded history
            (text, --json, --pdf FILE, --email; --detail lists every check)
  export    save the checks or the incidents as CSV or PDF, with filters
  forget    delete the recorded checks of websites, or the days of history
            older than 6 months / 2 years...
  speed     measure the internet speed (download, upload, ping)
  schedules list or run the scheduled reports (see "Scheduled reports")
  guide     print this guide ({CLI} guide "command line examples";
            {CLI} guide --pdf guide.pdf: as PDF with a table of contents)
  version   print the version
  {CLI} <command> -h lists every option of a command.

OPTIONS FOR EVERY COMMAND THAT USES HISTORY
  --data FOLDER      another data folder (default: the app's, {DATA})
  --period P         last-24h (default for report), today, yesterday,
                     this-week, last-week, this-month, last-month, last-30d,
                     all (default for export), last-<N>min, last-<N>h,
                     last-<N>d, last-<N>w, last-<N>mo, last-<N>y
                     (last-90min, last-6h, last-3d, last-2w, last-3mo...)
  --since T --until T  a custom period, ISO 8601 (2026-11-01T08:00; no zone
                     = UTC; --until defaults to now)

check / watch
  --url URL          your website (repeatable)
  --reference URL    a reference site (repeatable; default Google,
                     Cloudflare, Microsoft)
  --timeout S        seconds to wait for each answer (default 5)
  --record           (check) save the results in the history
  --interval S       (watch) seconds between checks (default 300)
  --cycles N         (watch) stop after N checks
  --quiet            (watch) do not print each result

report
  --json             JSON instead of text (for programs)
  --url URL          only these websites (repeatable)
  --detail CATEGORY  every check of "internet" or of one website, the missed
                     ones included
  --result R         with --detail: ok, fail, inconclusive, not-monitored
                     (up, down, not-monitored for the internet); several
                     separated by commas: --result fail,not-monitored
  --pdf FILE         write the report (or the --detail list) as PDF
  --email            email the report with the app's email settings

export checks | export incidents
  --format csv|pdf   (default csv)   --output FILE (a PDF needs one)
  --url URL --result ok|fail|inconclusive|not-monitored --error TEXT
                     (export checks) only the matching rows; --result takes
                     several, separated by commas (fail,inconclusive)

forget
  --url URL          delete every check of this website (repeatable)
  --removed          ... of every site that is no longer monitored
  --older-than T     delete every day of history older than T: 90d, 6mo, 2y

schedules [list | run NAME | run-due]

EXIT CODES
  check, report: 0 all good, 1 one of your websites is down, 2 the internet
  is down (or an error). Other commands: 0 done, 2 wrong usage or error.
  Scripts can use them:
{IFEXAMPLE}
`

const cliExamples = `Command line examples
=====================

(The outputs below are real; the addresses were replaced by example ones.)

CHECK NOW - is the internet up? is my website up?
{P}{CLI} check --url https://www.example.com/ --url https://shop.example.com/
    INTERNET: UP (3/3 reference sites reachable)
      [UP] https://www.google.com - 27.28ms
      [UP] https://www.cloudflare.com - 27.55ms
      [UP] https://www.microsoft.com - 30.95ms
    YOUR WEBSITES:
      [UP] https://www.example.com/ - 28.01ms
      [DOWN] https://shop.example.com/ - HTTP 404
  Exit code 1: one of your websites is down.

MONITOR WITHOUT THE APP (a server, a Raspberry Pi...)
{P}{CLI} watch --url https://www.example.com/ --url https://shop.example.com/ --interval 20
    imon: 3 reference site(s), 2 of your website(s), checking every 20s, history -> {DATA}
    2026-11-28T10:45:41+00:00 [UP] https://www.google.com - 12.89ms
    2026-11-28T10:45:41+00:00 [UP] https://www.cloudflare.com - 25.57ms
    2026-11-28T10:45:41+00:00 [UP] https://www.microsoft.com - 13.72ms
    2026-11-28T10:45:41+00:00 [UP] https://www.example.com/ - 27.21ms
    2026-11-28T10:45:41+00:00 [DOWN] https://shop.example.com/ - HTTP 404
    2026-11-28T10:46:01+00:00 [UP] https://www.google.com - 34.40ms
    ...
  Stopped (Ctrl+C) and started again later, it records the time it was not
  running:
    imon: not monitored from 2026-11-28T10:46:21+00:00 to 2026-11-28T10:47:38+00:00: imon was closed
    imon: 3 reference site(s), 2 of your website(s), checking every 20s, history -> {DATA}

REPORT OF THE LAST HOUR (text)
{P}{CLI} report --period last-1h
    imon availability report
    generated: 2026-11-28T10:48:06+00:00
    window:    since 2026-11-28T09:48:06+00:00

    INTERNET: UP (3/3 reference sites reachable, 100.00% of 5 cycles)
    STATE   URL                                        UPTIME  CHECKS  INCON     AVG ms INCIDENTS LAST CHECK
    --------------------------------------------------------------------------------------------------------
    UP      https://www.google.com                    100.00%       5      0       15.5         0 2026-11-28T10:47:58+00:00
    UP      https://www.cloudflare.com                100.00%       5      0       20.0         0 2026-11-28T10:47:58+00:00
    UP      https://www.microsoft.com                 100.00%       5      0       24.4         0 2026-11-28T10:47:58+00:00

    YOUR WEBSITES: 2  up: 1  down: 1  checks: 10  inconclusive: 0  overall uptime: 50.00%  open incidents: 1
    STATE   URL                                        UPTIME  CHECKS  INCON     AVG ms INCIDENTS LAST CHECK
    --------------------------------------------------------------------------------------------------------
    UP      https://www.example.com/                  100.00%       5      0       20.2         0 2026-11-28T10:47:58+00:00
    DOWN    https://shop.example.com/                   0.00%       5      0          -         1 2026-11-28T10:47:58+00:00

    imon availability report - Last hour
    window:    2026-11-28T09:48:06+00:00 -> 2026-11-28T10:48:06+00:00
    generated: 2026-11-28T10:48:06+00:00

    INTERNET CHECKS: UP 62.50%  DOWN 0.00%  INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)
    WEBSITE CHECKS:  OK 31.25%  FAIL 31.25%  INCONCLUSIVE 37.50% of 16 checks due (6 NOT MONITORED: imon was not checking)
    NOT MONITORED: 1m 17s (left out of the times below)
    INTERNET WITHOUT OUTAGES: 100.00%  (0 outage(s), 5 of 5 cycles OK, downtime 0s)
    TIME WITHOUT INCIDENTS: 50.00%  (downtime 1m 8s)
    INCIDENTS / MEASURES WITHOUT INCIDENTS: 1 / 5  (200.0 per 1000 OK measures; 5 failed, 0 inconclusive)

    CATEGORY                                 NO-INCIDENT%   DOWNTIME INCIDENTS       OK   FAILED  INCON  INC/1000 OK
    ----------------------------------------------------------------------------------------------------------------
      ref: https://www.google.com                 100.00%         0s         0        5        0      0            -
      ref: https://www.cloudflare.com             100.00%         0s         0        5        0      0            -
      ref: https://www.microsoft.com              100.00%         0s         0        5        0      0            -
    https://www.example.com/                      100.00%         0s         0        5        0      0          0.0
    https://shop.example.com/                       0.00%      1m 8s         1        0        5      0          n/a

  The report first shows the current state of every site, then the report
  of the period: 3 checks were missed while imon was closed - the shares at
  the top tell it at once.

EVERY CHECK OF THE INTERNET IN THE PERIOD (the missed ones included)
{P}{CLI} report --period last-1h --detail internet
    ... (the report above, then:)
    imon detailed report - Internet - 8 check(s), 2026-11-28T09:48:06+00:00 -> 2026-11-28T10:48:06+00:00
    Checks in this window: UP 62.50%  DOWN 0.00%  INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)
    Reference site reliability in this window:
      https://www.google.com                    100.00%       5 checks      0 failed  avg 15.5 ms
      https://www.cloudflare.com                100.00%       5 checks      0 failed  avg 20.0 ms
      https://www.microsoft.com                 100.00%       5 checks      0 failed  avg 24.4 ms

    TIME                      STATE  REACHABLE  google.com              cloudflare.com          microsoft.com
    2026-11-28T10:47:58+00:00 UP           3/3  OK 10 ms                OK 9 ms                 OK 16 ms
    2026-11-28T10:47:38+00:00 UP           3/3  OK 8 ms                 OK 11 ms                OK 5 ms
    2026-11-28T10:47:21+00:00 NOT MONITORED     Not checked: imon was closed
    2026-11-28T10:47:01+00:00 NOT MONITORED     Not checked: imon was closed
    2026-11-28T10:46:41+00:00 NOT MONITORED     Not checked: imon was closed
    2026-11-28T10:46:21+00:00 UP           3/3  OK 13 ms                OK 7 ms                 OK 10 ms
    2026-11-28T10:46:01+00:00 UP           3/3  OK 34 ms                OK 47 ms                OK 77 ms
    2026-11-28T10:45:41+00:00 UP           3/3  OK 13 ms                OK 26 ms                OK 14 ms

ONLY THE CHECKS OF ONE WEBSITE MISSED WHILE IMON WAS NOT CHECKING
{P}{CLI} report --period last-1h --detail https://shop.example.com/ --result not-monitored
    imon detailed report - https://shop.example.com/ - 3 check(s) with result NOT MONITORED, 2026-11-28T09:48:06+00:00 -> 2026-11-28T10:48:06+00:00
    Checks in this window: OK 0.00%  FAIL 62.50%  INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)
    TIME                      RESULT         HTTP    LATENCY  ERROR              INTERNET
    2026-11-28T10:47:21+00:00 NOT MONITORED     -          -  Not checked: imon was closed -
    2026-11-28T10:47:01+00:00 NOT MONITORED     -          -  Not checked: imon was closed -
    2026-11-28T10:46:41+00:00 NOT MONITORED     -          -  Not checked: imon was closed -

SEVERAL RESULTS AT ONCE, ANY NUMBER OF MINUTES, DAYS OR WEEKS
{P}{CLI} report --period last-3d --detail https://shop.example.com/ --result fail,not-monitored
{P}{CLI} export checks --period last-90min --result fail,inconclusive --output last-90-minutes.csv
{P}{CLI} export checks --period last-2w --result not-monitored

REPORTS FOR PROGRAMS AND FILES
{P}{CLI} report --period last-30d --json > report.json
{P}{CLI} report --period yesterday --pdf yesterday.pdf
{P}{CLI} report --period last-3mo --detail internet --result down --pdf outages.pdf
{P}{CLI} report --since 2026-11-01 --until 2026-11-15T12:00 --url https://www.example.com/

EXPORT THE FAILED CHECKS OF A WEBSITE (CSV on the screen, or --output FILE)
{P}{CLI} export checks --url https://shop.example.com/ --result fail
    checked_at,url,kind,result,http_status,latency_ms,error,cycle,until
    2026-11-28T10:45:41+00:00,https://shop.example.com/,user,FAIL,404,13.594,HTTP 404,8b29354af76e42d2867bf4570fdc69ce,
    2026-11-28T10:46:02+00:00,https://shop.example.com/,user,FAIL,404,8.103,HTTP 404,70c54cb41736407c8dfe4a037e1bb838,
    2026-11-28T10:46:21+00:00,https://shop.example.com/,user,FAIL,404,2.468,HTTP 404,1b6fb32b1ff04ba8846b31aa766c3d90,
    2026-11-28T10:47:38+00:00,https://shop.example.com/,user,FAIL,404,2.837,HTTP 404,8944800a6bc44b50b459c9f1d51cd9d2,
    2026-11-28T10:47:58+00:00,https://shop.example.com/,user,FAIL,404,2.092,HTTP 404,1e5d45c22a664c8dae1ef3381c8df69d,

MORE EXPORTS
{P}{CLI} export checks --output all-checks.csv
{P}{CLI} export checks --period last-7d --error "HTTP 503" --output 503.csv
{P}{CLI} export checks --result not-monitored       # when imon could not check, and why
    checked_at,url,kind,result,http_status,latency_ms,error,cycle,until
    2026-11-28T10:46:21+00:00,,imon,NOT_MONITORED,0,0.000,imon was closed,,2026-11-28T10:47:38+00:00
{P}{CLI} export incidents --format pdf --output incidents.pdf
    imon-cli: wrote 1 incidents to incidents.pdf

CLEAR THE STATISTICS OF A WEBSITE
{P}{CLI} forget --url https://shop.example.com/
    Deleted 5 check(s) of 1 site(s):
      https://shop.example.com/
{P}{CLI} forget --removed
    Nothing to delete: every recorded check belongs to a monitored site.

DELETE THE HISTORY OLDER THAN A YEAR (the app does it by itself: Keep history)
{P}{CLI} forget --older-than 12mo
    Deleted 14 day(s) of history older than 12 months (2025-11-29).

SCHEDULED REPORTS (created in the app: Schedule... next to Email...)
{P}{CLI} schedules
    Daily report  [3f9c1a2b7d4e]
      Every day at 08:00 (from 2026-11-29): the report (every category), yesterday, PDF and CSV - saved in {REPORTS}
      next: Mon 2026-11-30 08:00, Tue 2026-12-01 08:00, Wed 2026-12-02 08:00
      last: 2026-11-29 08:55:18 saved {REPORTS}{SEP}imon-report-2026-11-28-to-2026-11-29.pdf, {REPORTS}{SEP}imon-report-2026-11-28-to-2026-11-29.csv
    Failures every 4 hours  [8a1b2c3d4e5f]
      Every 4 hours from 2026-11-29 08:00: the recent checks (only FAIL or NOT MONITORED), last 3 days, CSV - saved in {REPORTS}
      next: Sun 2026-11-29 12:00, 16:00, 20:00
{P}{CLI} schedules run "Daily report"
    Daily report: saved {REPORTS}{SEP}imon-report-2026-11-28-to-2026-11-29.pdf, {REPORTS}{SEP}imon-report-2026-11-28-to-2026-11-29.csv

THE GUIDE AS PDF (with a table of contents)
{P}{CLI} guide --pdf imon-guide.pdf
    imon-cli: wrote the guide to imon-guide.pdf

INTERNET SPEED (your figures will differ)
{P}{CLI} speed --record
    INTERNET SPEED: Download 94.67 Mbps · Upload 17.88 Mbps · Ping 14.2 ms  (measured 2026-11-28T10:48:19+00:00, 6.4s)
      ping www.google.com                           14.2 ms
      ping www.cloudflare.com                       11.8 ms
      ping www.microsoft.com                        19.5 ms

VERSION
{P}{CLI} version
    imon {VERSION}
`

const adminCommon = `Administration
==============

THE DATA FOLDER: {DATA}
  sites.json            your websites and the reference sites
  settings.json         the settings (below)
  history/YYYY-MM-DD.jsonl  every check, one file per day (UTC), plus the
                        periods not monitored ("gap") and imon starting,
                        stopping and changing its interval ("event")
  heartbeat.json        the last moment imon was seen running (each minute)
  speedtests.jsonl      the speed tests
  imon.log              problems worth knowing about (and the scheduled
                        reports that failed)
  oauth-clients.json    optional: application IDs for "Sign in with ..."
  The app and {CLI} use the same folder ({CLI} --data FOLDER another one).

settings.json (edit it while imon is stopped)
  interval_seconds        300     check the internet every (10 to 86400)
  keep_history            "1y"    how much history is kept: "6mo", "2y",
                                  "90d" or "all" (Keep history... in the app)
  timeout_seconds         5       seconds to wait for an answer
  history_days            365     older settings files: days kept (0 = all)
  blocked_counts_as_down  false   count 401/403/406/429 answers as down
  user_agent              ""      the browser name sent ("" = a normal browser)
  cpu_cores               1       processor cores imon may use (0 = all)
  notifications           true    alerts when something goes down / comes back
  web_port                0       macOS / Linux window port (0 = automatic)
  email                   {...}   the email settings (the app edits them)
  schedules               [...]   the scheduled reports (the app edits them)
sites.json: per website, interval_seconds (0 or absent: with the internet).

BACKUP AND MOVING TO ANOTHER COMPUTER
  Stop imon, copy the whole folder, start imon. On the new computer: install
  imon, stop it, put the folder in place, start it. (Passwords saved on
  Windows are encrypted for your Windows account: enter them again there.)

KEEPING THE HISTORY SMALL (so imon stays fast)
  Options / Menu > Keep history...: "Delete history older than ... months"
  or "... years" (or "Keep everything"). The days older than that are
  deleted at once and then once a day; imon reads the whole history into
  memory when it starts, so a smaller history starts faster. The dialog
  shows how much history there is (days, since, MB on disk).
  Also: Your websites > Clear history... (one site); Delete history of
  removed sites...; {CLI} forget --older-than 6mo; or delete day files in
  history/ while imon is stopped.

A LIGHT LOAD
  imon uses one processor core at a low priority by default (Options / Menu
  > Use only one processor core). Checking every 5 minutes costs almost
  nothing; very short intervals load the computer and the network.

MORE THAN ONE DATA FOLDER
  {CLI} --data D:\imon-office watch ... keeps a separate history (e.g. one
  per office or per customer); report / export with the same --data.
`

const adminWindows = `
INSTALLING, UPDATING, UNINSTALLING
  imon-<version>-windows-setup.exe installs imon for you (no administrator
  rights needed) in %LocalAppData%\Programs\imon. When imon is installed
  it asks what to do: Upgrade (or Repair), Change the options (start with
  Windows, desktop shortcut, "Add imon to the PATH" for imon-cli), or
  Uninstall. A running imon is closed first and started again at the end.
  Silent (for administrators and scripts):
    > imon-{VERSION}-windows-setup.exe /VERYSILENT /SUPPRESSMSGBOXES
    > imon-{VERSION}-windows-setup.exe /VERYSILENT /TASKS="startup,addtopath,!desktopicon"
    > imon-{VERSION}-windows-setup.exe /VERYSILENT /ALLUSERS /DIR="C:\Tools\imon"
    > "%LocalAppData%\Programs\imon\unins000.exe" /VERYSILENT
  (/LOG=setup.log writes a log.) A silent update starts imon again if it
  was running. Uninstalling keeps the data folder.
  No installation: imon-<version>-windows-x64.zip - extract it and run
  imon.exe (arm64.zip for Windows on ARM).

RUNNING imon-cli watch AS A SCHEDULED TASK (instead of the app)
  > schtasks /Create /TN "imon watch" /SC ONSTART /RU SYSTEM /TR "\"C:\Program Files\imon\imon-cli.exe\" watch --data C:\imon-data --quiet"
  Use either the app or a watch per data folder, not both at once.

A DAILY REPORT BY EMAIL FROM A SCHEDULED TASK
  > schtasks /Create /TN "imon daily report" /SC DAILY /ST 08:00 /TR "\"%LocalAppData%\Programs\imon\imon-cli.exe\" report --period yesterday --email"
  (The app can do it too: Email settings > Automatic report.)
`

const adminMac = `
INSTALLING, UPDATING, UNINSTALLING
  Drag imon from imon-<version>-macos.dmg to Applications (to update,
  quit imon and replace it). To uninstall: Quit imon, turn off "Start imon
  at login", delete imon from Applications. The data folder is kept.
  The command line alone: imon-cli-<version>-macos.tar.gz.

RUNNING imon-cli watch IN THE BACKGROUND (launchd), e.g.
  ~/Library/LaunchAgents/local.imon-watch.plist running
    /usr/local/bin/imon-cli watch --quiet
  then: launchctl load ~/Library/LaunchAgents/local.imon-watch.plist
  Use either the app or a watch per data folder, not both at once.

A DAILY REPORT BY EMAIL (cron)
{P}crontab -e
    0 8 * * * /usr/local/bin/imon-cli report --period yesterday --email
`

const adminLinux = `
INSTALLING, UPDATING, UNINSTALLING
  Chromebook: double-click imon_<version>_amd64.deb (arm64 / armhf for ARM
  Chromebooks) in Files > Install. Linux:
{P}sudo apt install ./imon_{VERSION}_amd64.deb     # install or update
{P}sudo apt remove imon                        # uninstall (data kept)
  Without installing: imon-<version>-linux-x64.tar.gz, run ./imon.

RUNNING imon-cli watch ON A SERVER (systemd), e.g. /etc/systemd/system/imon-watch.service:
    [Service]
    ExecStart=/usr/bin/imon-cli watch --data /var/lib/imon --quiet
    Restart=always
{P}sudo systemctl enable --now imon-watch.service
  Stopping it (SIGTERM) is recorded: "imon was stopped by the system".
  Use either the app or a watch per data folder, not both at once.

A DAILY REPORT BY EMAIL (cron)
{P}crontab -e
    0 8 * * * imon-cli report --period yesterday --email

THE WINDOW FROM ANOTHER COMPUTER
  The window only answers on this computer (localhost), protected by a key.
`

const trouble2 = `Troubleshooting
===============

"imon was closed" / missed checks I did not expect
  imon only checks while it runs. Leave it running (close the window, do not
  exit), and let it start with {OS}:
  {AUTOSTART}.

Everything is INCONCLUSIVE or "not connected to any network"
  The computer had no network (Wi-Fi off, cable unplugged, airplane mode).
  imon waits up to 20 seconds for a connection before each check.

"A security program on this computer blocked imon's connections"
  A firewall or antivirus refuses imon's connections: allow imon
  ({EXE}) in it.

A website works in my browser but imon says FAIL
  Look at the error (Recent checks, Error filter): HTTP 404 = wrong address,
  SSLError = certificate problem, ReadTimeout = too slow (more than the
  time-out), ConnectionError = no answer. Sites that refuse automated
  programs (401/403/429) count as OK ("blocks bots").

The internet is DOWN but it works
  Your reference sites may be blocked on your network: add ones that work
  there (Reference sites tab) and remove the blocked ones.

"That is too often"
  The interval must leave time for the checks: choose at least the minimum
  imon gives.

Email does not send
  Use an app password (Gmail, Yahoo, AOL) or "Sign in with Google /
  Microsoft"; "Send test email" shows the server's explanation.
{TROUBLEPLAT}
Logs: imon.log in the data folder ({DATA}).
`

const troubleWindows = `
"Windows protected your PC" the first time
  imon is free and not signed with a paid certificate: More info > Run
  anyway.

The icon is not next to the clock
  Windows may hide it behind the ^ arrow: drag it next to the clock.
`

const troubleMac = `
"imon cannot be opened / Apple cannot check it"
  System Settings > Privacy & Security > Open Anyway (macOS 14 and older:
  right-click imon > Open).
`

const troubleLinux = `
The window does not open on a Chromebook
  Settings > About ChromeOS > Developers > Linux development environment >
  Port forwarding: add the port shown by "imon status" (usually 8008), or
  open http://penguin.linux.test:8008.
`

var platforms = map[string]map[string]string{
	"windows": {
		"DATA":       "%AppData%\\imon",
		"CLI":        "imon-cli",
		"P":          "    > ",
		"APPWHERE":   "On Windows it is a regular program with an installer; it lives\n     next to the clock.",
		"KEEP":       "closing the window keeps it monitoring next to the clock, and it can\n     start when you sign in to Windows.",
		"EMAILMENU":  "File > Email settings...",
		"OS":         "Windows",
		"AUTOSTART":  "Options > Start imon when Windows starts",
		"EXE":        "%LocalAppData%\\Programs\\imon\\imon.exe",
		"CLIWHERE":   "imon-cli.exe is installed next to imon.exe (%LocalAppData%\\Programs\\imon,\nor C:\\Program Files\\imon). Open a Command Prompt or PowerShell and type it\nwith its folder, or choose \"Add imon to the PATH\" in the installer to type\njust imon-cli anywhere:\n    > cd \"%LocalAppData%\\Programs\\imon\"\n    > imon-cli --help",
		"IFEXAMPLE":  "    > imon-cli check --url https://www.example.com >nul\n    > if errorlevel 2 (echo internet down) else if errorlevel 1 (echo site down)",
		"SCHEDMENU":  "File > Scheduled reports...",
		"REPORTS":    "C:\\Users\\you\\Documents\\imon reports",
		"SEP":        "\\",
		"GUIDEWHERE": "This guide is also a PDF with a table of contents, and a video shows the\n  command line examples running (dark background, light text): Help > The\n  guide as PDF, Help > Video; in the installation folder and the Start menu:\n  imon-guide.pdf and imon-cli-examples.mp4.",
	},
	"macos": {
		"DATA":       "~/Library/Application Support/imon",
		"CLI":        "imon-cli",
		"P":          "    $ ",
		"APPWHERE":   "On macOS it is imon.app, an icon in the menu bar; its window is\n     shown by your web browser.",
		"KEEP":       "closing the browser window keeps it monitoring, and it can start at\n     login.",
		"EMAILMENU":  "Menu > Email settings...",
		"OS":         "your Mac",
		"AUTOSTART":  "the menu bar icon > Start imon at login",
		"EXE":        "/Applications/imon.app",
		"CLIWHERE":   "The command line is in imon-cli-<version>-macos.tar.gz (copy imon-cli to\n/usr/local/bin), and the app itself runs its commands too:\n    $ /Applications/imon.app/Contents/MacOS/imon report --period today",
		"IFEXAMPLE":  "    $ imon-cli check --url https://www.example.com >/dev/null\n    $ case $? in 0) echo ok;; 1) echo \"site down\";; 2) echo \"internet down\";; esac",
		"SCHEDMENU":  "Menu > Scheduled reports...",
		"REPORTS":    "/Users/you/Documents/imon reports",
		"SEP":        "/",
		"GUIDEWHERE": "This guide is also a PDF with a table of contents, and a video shows the\n  command line examples running: Menu > Help > The guide as PDF / Video;\n  in imon.app/Contents/Resources (imon-guide.pdf, imon-cli-examples.mp4).",
	},
	"linux": {
		"DATA":       "~/.config/imon",
		"CLI":        "imon-cli",
		"P":          "    $ ",
		"APPWHERE":   "On a Chromebook or Linux it runs in the background; its window is\n     shown by Chrome (installable as an app).",
		"KEEP":       "closing the browser window keeps it monitoring, and it starts again\n     when Linux starts.",
		"EMAILMENU":  "Menu > Email settings...",
		"OS":         "Linux",
		"AUTOSTART":  "Menu > Start imon when Linux starts",
		"EXE":        "/usr/bin/imon",
		"CLIWHERE":   "imon-cli is installed with the app (/usr/bin/imon-cli); \"imon <command>\"\nruns the same commands:\n    $ imon-cli --help\n    $ imon report --period today",
		"IFEXAMPLE":  "    $ imon-cli check --url https://www.example.com >/dev/null\n    $ case $? in 0) echo ok;; 1) echo \"site down\";; 2) echo \"internet down\";; esac",
		"SCHEDMENU":  "Menu > Scheduled reports...",
		"REPORTS":    "/home/you/imon reports",
		"SEP":        "/",
		"GUIDEWHERE": "This guide is also a PDF with a table of contents, and a video shows the\n  command line examples running: Menu > Help > The guide as PDF / Video;\n  in /usr/share/doc/imon (imon-guide.pdf, imon-cli-examples.mp4).",
	},
}
