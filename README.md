# imon

Internet and website availability monitor for **Windows**, **macOS** and
**Chromebooks** (and Linux).

imon checks your internet connection and your websites around the clock and
shows the state, incidents and reports in its own window. It runs in the
background with a small icon that shows the state at a glance (green: all
good, amber: one of your websites is down, red: the internet is down) and
tells you when something goes down or comes back.

* **Windows**: a regular Windows desktop application with an installer. It
  lives in the notification area next to the clock and can start when you
  sign in to Windows. No web server, no browser.
* **macOS**: `imon.app`, an icon in the menu bar (top right of the screen);
  it can start at login. Its window is shown by your web browser.
* **Chromebook** (and Linux): installed with one click in the Chromebook's
  Linux environment; its window is shown by Chrome and can be installed as an
  app. It runs entirely on the Chromebook, like the other versions.

Everything imon records is kept in plain JSON files on your computer.

* **Trustworthy data** - three highly available *reference sites* (Google,
  Cloudflare, Microsoft by default) are always checked. The internet counts as
  **UP** when at least one of them answers. If all of them fail, failed checks of
  *your* websites in that cycle are recorded as **inconclusive** instead of
  downtime, so a local outage never shows up as downtime of your sites.
* **Your websites and reference sites** - add, change and remove them in the
  window; every change applies at once.
* **Check now**, a check interval you choose - for the internet (every 5
  minutes by default) and, if you like, **for each website** (every hour,
  for example) - never so often that the checks would overlap, and an
  **internet speed** test (download, upload, ping).
* **Scheduled reports** - the report, the checks of one category, the
  incidents or the recent checks made by themselves every *N* minutes,
  hours, days, weeks or months (every 4 hours, every 2 weeks...), for the
  last *N* minutes to years or from one date to another, emailed to the
  people you choose with your subject, and / or saved as PDF / CSV files in
  a folder with a name that includes the period (so files never replace
  each other, unless you want them to).
* **A small, fast history** - keep the last *N* months or years (older days
  are deleted automatically), or everything.
* **A complete guide** - Help > General (F1): how to run and administer the
  app and the command line, with examples and their real output; also as a
  PDF with a table of contents and a video of the command line, installed
  with imon.
* **Reports** for the last 24 hours, today, yesterday, the last 30 days, the
  last *N* minutes, hours, days, weeks, months or years, all time or any period from one date
  and time to another: % of time without incidents, incidents vs. measures
  without incidents, and every single check, with CSV and PDF export.
* **An honest record** - imon also records when it could *not* monitor, and
  why: imon was closed or being updated, the computer was off, asleep or
  restarted, it had no network, a firewall or antivirus blocked the checks,
  or it was too busy. Those periods are *not monitored* (inconclusive): they
  are listed with their reason and left out of every figure instead of being
  counted as up or down.
* **Recent checks with filters** - by period, address, result and error;
  the result filter has a check box for each result - tick one or more of
  OK, FAIL, INCONCLUSIVE and NOT MONITORED (the Reports lists have the same
  filter); email, CSV and PDF use the same filters.
* **Exports for people and programs** - the reports, the incidents and every
  recorded check can be saved as **PDF** (to read and share) and **CSV** (for
  spreadsheets, scripts and other programs).
* **Email reports** - send the report of any period, the checks of one
  website with a filter (e.g. only the failed ones), the incidents or the
  filtered recent checks by email with one click, to the usual recipients or to anyone
  you type; or the report automatically every day (yesterday's report) or
  every Monday (last week's report), with the PDF and CSV attached. Setting it up is simple: **Use
  Gmail**, **Use Outlook.com / Hotmail**, **Use Yahoo Mail** and 13 more -
  sign in with Google or Microsoft and allow imon to send email, or follow
  the step-by-step app password instructions. Your own mail server works too.
* **Notifications** when the internet or one of your websites goes down or
  comes back (can be switched off).
* **Light on slow computers** - imon uses one processor core at a lower
  priority than your programs, so the mouse and your work never wait for it.
* **Clear the statistics of a website** - delete its recorded checks (for
  example when you no longer want to monitor it, or to start counting again).
* Every list is shown in pages of 25, 50 or 100 rows.

## Download and start (Windows)

Get the latest version from the
[Releases page](https://github.com/kehsiaocuba-ux/imon/releases/latest):

* `imon-<version>-windows-setup.exe` - the installer (recommended): Start
  menu entries (imon, *imon guide (PDF)*, *imon command line examples
  (video)*), optional desktop shortcut, and **Start imon when I sign in to
  Windows** (checked by default), or
* `imon-<version>-windows-x64.zip` - no installation: extract it and double-click `imon.exe`
  (`-arm64.zip` for Windows on ARM).

imon is free and not signed with a paid certificate, so the first time Windows
may show *"Windows protected your PC"*: click **More info**, then **Run anyway**.

imon runs in the **notification area** (next to the clock; Windows may put
it behind the **^** arrow - drag it next to the clock to always see it):

* **Closing the window** hides it; monitoring goes on. Click the icon to open
  the window again.
* **Right-click the icon**: *Open imon*, *Check all now*, *Start imon when
  Windows starts*, *Notify me when the internet or a website goes down*, and
  **Exit imon**, which stops monitoring (also **File > Exit**).
* With *Start imon when Windows starts* imon starts in the background when
  you sign in (only the icon, no window). The installer sets this; change it
  in the icon's menu or in **Options**.

Opening imon again while it runs brings its window to the front. Requires
Windows 10 or 11, 64-bit. The uninstaller (Settings > Apps) removes imon and
its start at sign-in, and keeps your data.

**Updating**: run the new `imon-<version>-windows-setup.exe`. When imon is
already installed, its first page says which version is installed and asks
what to do:

* **Upgrade to imon *x.y.z*** (or **Repair** when it is the same version) -
  keeps the folder and the options as they are;
* **Change the options** - shows *Start imon when I sign in*, the desktop
  shortcut and the command line option as they are now, to change them;
* **Uninstall imon**.

If imon is running, Setup closes it first (imon saves its history and
records that it was being updated) and starts it again when you click
**Finish** (*Start imon now*). Your settings, websites and history are never
touched. A silent update (`/VERYSILENT`) starts imon again in the background
if it was running.

## Download and start (macOS)

1. Download `imon-<version>-macos.dmg` from the
   [Releases page](https://github.com/kehsiaocuba-ux/imon/releases/latest),
   open it and drag **imon** to **Applications**.
2. Open imon from Applications. imon is free and not notarized by Apple, so
   the first time macOS says it cannot check it: click **Done**, then open
   **System Settings > Privacy & Security** and click **Open Anyway** (on
   macOS 14 and older: right-click imon > **Open** > **Open**).
3. The imon icon appears in the **menu bar** (top right of the screen) and the
   imon window opens in your web browser (Safari: **File > Add to Dock** gives
   it its own window and Dock icon).

The menu bar icon shows the state; its menu has the state line, *Open imon*,
*Check all now*, **Start imon at login**, *Notify me when the internet or a
website goes down* and **Quit imon** (stops monitoring). Closing the browser
window does not stop monitoring. Requires macOS 12 or newer (Intel or Apple
silicon).

## Download and start (Chromebook)

1. Turn on Linux once: **Settings > About ChromeOS > Developers > Linux
   development environment > Set up** (on older ChromeOS: *Settings >
   Advanced > Developers*). It takes a few minutes. (School or work
   Chromebooks may have it switched off by the administrator.)
2. Download the package for your Chromebook from the
   [Releases page](https://github.com/kehsiaocuba-ux/imon/releases/latest):
   * `imon_<version>_amd64.deb` - Chromebooks with an Intel or AMD processor,
   * `imon_<version>_arm64.deb` - ARM processors (for example MediaTek,
     Qualcomm); `imon_<version>_armhf.deb` for older ARM models.

   Not sure? Open the *Terminal* app and type `dpkg --print-architecture`.
3. Open the **Files** app, double-click the `.deb` file and click **Install**.
4. Open **imon** from the launcher (in the *Linux apps* folder). The imon
   window opens in Chrome. To give it its own window and icon: Chrome menu
   **⋮ > Cast, save and share > Install page as app** (or the install icon in
   the address bar).

On a Chromebook imon keeps monitoring when its window is closed, and starts
again by itself when Linux starts (switch this off in imon's **Menu**); Linux
starts when you open imon or any Linux app after turning the Chromebook on.
**Menu > Stop imon** stops monitoring. If the window does not open, add the
port shown by `imon status` (usually 8008) under *Settings > About ChromeOS >
Developers > Linux development environment > Port forwarding*, or open
`http://penguin.linux.test:8008`.

On Linux (Debian, Ubuntu...): `sudo apt install ./imon_<version>_amd64.deb`
and start imon from the applications menu, or run `./imon` from the
`imon-<version>-linux-*.tar.gz` archive.

## The window

| Part | Contents |
|---|---|
| Top | **Internet is UP / DOWN** with the reachable reference sites and the last check; the latest internet speed; **Check all now**, **Test internet speed**, **Check every** *number* *seconds / minutes / hours* (5 minutes by default; see [How often imon checks](#how-often-imon-checks)) |
| Your websites | add a website; per site: state, uptime, checks, inconclusive checks, average latency, incidents, last status, how often it is checked; **Check now**, **Change address...**, **Check every...** (with the internet, or its own interval), **Clear history...**, **Remove...** |
| Reference sites | the sites that decide whether the internet is up; add, check, change, clear history, remove (the last one cannot be removed; a warning appears below three) |
| Reports | period (last 24 hours, today, yesterday, last 30 days, last *N* minutes / hours / days / weeks / months / years, all time, or from a date and time to another), the shares of UP / DOWN / INCONCLUSIVE checks (the NOT MONITORED ones included - see [Missed checks](#missed-checks-and-the-shares-of-up--down--inconclusive)), the key figures and the time *not monitored* with its reasons, one row per category (internet, each reference site, each website); **Email report...**, **Save CSV...**, **Save PDF...**, **Schedule...**; select a row to list every check of it - the missed ones too - with its shares, and filter them with **Result**, a drop-down list with a check box left of each result: tick one or more of OK, FAIL, INCONCLUSIVE, NOT MONITORED (UP, DOWN, NOT MONITORED for the internet) - the filter stays when you select another row; **Email...**, **Save as CSV / PDF**, **Schedule...** of that list |
| Incidents | every outage of your websites: start, end, failed checks, error, ongoing/resolved; **Email...**, **Save as CSV... / Save as PDF...**, **Schedule...** |
| Recent checks | every check and every period imon could not monitor, newest first, with filters: **Period** (the same choices as the reports), **Address** (a website, a reference site or a removed site), **Result** (a drop-down list with check boxes: tick one or more of OK, FAIL, INCONCLUSIVE - checks made that tell nothing - and NOT MONITORED - the periods imon could not check), **Error** (the errors found in that period, e.g. *HTTP 503*, *ConnectionError*), **Show all**; **Email...** (newest 5,000 as PDF, 50,000 as CSV), **Save as CSV...** (every row that matches), **Save as PDF...** (the newest 5,000), **Schedule...** - all use the filters |
| Menu **File** | **Email settings...**, **Scheduled reports...**, **Delete history of removed sites...**, **Open data folder**, **Exit** |
| Menu **Options** | **Start imon when Windows starts**, **Notify me when the internet or a website goes down**, **Keep history...** (delete the history older than *N* months or years automatically), **Use only one processor core** (on by default, recommended for slow computers) |
| Menu **Help** | **General** (F1): the guide - how to run and administer the app and the command line, with examples and their output (topics: General, Starting and stopping, The window, Checks and missed checks, Reports and exports, Email, Command line, Command line examples, Administration, Troubleshooting; also *Scheduled reports*); **The guide as PDF** (with a table of contents and bookmarks); **Video: the command line examples**; **imon on GitHub**; **About imon** |

The Chromebook window has the same tabs and buttons; its **Menu** button
holds **Help** (the same guide, also F1, with *The guide as PDF* and the
video), the email settings, **Scheduled reports...**, **Keep history...**,
the history of removed sites, the options (one processor core, start imon
when Linux starts), *About* and **Stop imon**. The guide is also printed by
`imon-cli guide` (`imon-cli guide examples` for one topic).
Saved files go to the *Downloads* folder.

Every list has **« First / ‹ Previous / Next › / Last »** buttons and a
*Rows per page* choice (25, 50 or 100) under it. Times are shown in your computer's time zone; "Today" and "Yesterday" start
at your local midnight.

## Saving reports, incidents and checks (PDF and CSV)

PDF files are meant to be read, printed or sent to someone; they show times in
your computer's time zone. CSV files are meant for spreadsheets (Excel,
LibreOffice) and programs: comma-separated, UTF-8, one header line, times in
UTC (ISO 8601, e.g. `2026-11-27T06:42:52+00:00`), numbers without thousands
separators.

| Export | CSV columns |
|---|---|
| Recent checks > **Save as CSV...** | `checked_at, url, kind, result, http_status, latency_ms, error, cycle, until` - the checks matching the filters, oldest first; `kind` is `reference`, `user` or `removed` (no longer monitored); `result` is `OK`, `FAIL`, `INCONCLUSIVE` (the check tells nothing about the site: the internet was down, or this computer blocked it) or `NOT_MONITORED` (a period imon could not check: `checked_at` is its start, `until` its end - empty while it goes on - and `error` its reason; `kind` is `imon`); `http_status` is 0 when the site did not answer; checks of the same `cycle` ran together |
| Incidents > **Save as CSV...** | `url, started_at, last_failed_at, status, failed_checks, error` - newest first; `status` is `ongoing` or `resolved` (the site answered again at the next check) |
| Reports > **Save report CSV...** | `category, url, window_start, window_end, time_without_incidents_pct, downtime_seconds, incidents, measures, measures_ok, measures_failed, inconclusive, incidents_per_1000_ok, first_checked_at, last_checked_at, not_monitored_seconds, missed_checks` - one row for the internet, each reference site and each website (`not_monitored_seconds`: the time of the period imon could not monitor; `missed_checks`: the checks due but not made) |
| Reports > list of checks > **Save as CSV...** | every check of the selected row and result filter, the missed checks included (`NOT_MONITORED`; the internet list has a `note` column: *Not checked: reason*) |

Saving every check of a long history (millions of rows) runs in the background
and does not block the window. The PDF of the recent checks holds the newest
5,000 rows matching the filters (a PDF of millions of rows would be unusable);
the CSV always has all of them. The report PDF ends with the periods not
monitored (from, to, duration, reason).

## Email reports

**File > Email settings...** (Chromebook: **Menu > Email settings...**, or
**Email report...** the first time) asks *"Which email do you use?"*:

| Choice | What happens |
|---|---|
| **Use Gmail** | **Sign in with Google**: Google's page asks you to allow imon to *send email* for you - imon cannot read, change or delete your mail, and it never sees your password. Or: an app password, with the steps and a button that opens Google's page |
| **Use Outlook.com / Hotmail**, **Use Microsoft 365** | **Sign in with Microsoft**, the same way (or an app password / password) |
| **Use Yahoo Mail**, **iCloud Mail**, **AOL Mail**, **Zoho Mail**, **Yandex Mail**, **Fastmail**, **AT&T Mail** | an app password: imon shows the steps and opens the right page of your account; the mail server is filled in for you |
| **Use GMX**, **mail.com**, **WEB.DE**, **Xfinity / Comcast** | your password, after allowing other programs in the mail settings (imon tells where) |
| **Use Proton Mail** | through Proton Mail Bridge on the same computer (paid Proton plans) |
| **Other email or my own mail server (advanced)** | every SMTP setting (server, port, STARTTLS / SSL / none, user name, password, sender) - for company and self-hosted mail servers |

Then enter the addresses that receive the reports (several, separated by
commas; empty = your own address), click **Send test email**, then **Save**.

* **Email report...** on the Reports tab sends the report of the selected
  period now. **Email...** next to the list of checks sends the checks of the
  selected row with its filter (for example only the FAIL checks of one
  website); **Email...** on *Incidents* sends the incidents, and on *Recent
  checks* the checks shown with the filters (period, address, result, error).
  Each asks **Send to** (your usual recipients are filled in; type any
  addresses).
* **Automatic report**: *Every day* sends yesterday's report, *Every Monday*
  sends last week's report (Monday to Sunday), at the hour you choose. imon
  must be running to send it; a report missed while the computer was off is
  sent the next time imon runs. If sending fails imon tries again 30 minutes later.

The mail contains the key figures as text and has the report attached as PDF
and CSV. On Windows passwords and sign-ins are stored in `settings.json`
encrypted with your Windows account (DPAPI): only you, on this computer, can
decrypt them. On Chromebooks and Linux `settings.json` is readable by your
user only. imon never sends a password over an unencrypted connection to
another computer.

"Sign in with Google / Microsoft" needs imon to be registered with those
providers (free, once, by whoever publishes imon): see
[docs/email-sign-in.md](docs/email-sign-in.md). Copies of imon built without
those IDs offer the app-password way only.

### If sending fails

* **Gmail, Yahoo, AOL** need an **app password** (16 letters), not your normal
  password. imon asks before using a password that does not look like one.
* **Yahoo / AOL "AUTH005 - Too many bad auth attempts"**: the password was
  refused (usually the normal password instead of an app password) and Yahoo
  now blocks sign-ins from other apps for a while. Create a new app password,
  wait about an hour, then click **Send test email** once.
* imon explains each refusal for your email service, and it **never retries a
  refused password by itself** (retrying is what makes Yahoo block the
  account): after fixing the settings, the automatic report resumes.

## Notifications

imon tells you when the internet goes down or comes back, and when one of
your websites goes down (with the error) or answers again (with how long it
was down). Windows: a notification from the imon icon; macOS: a notification
in the Notification Center; Chromebook / Linux: a system notification (and a
message in the imon window). Switch them off with *Notify me when the
internet or a website goes down* (Windows: Options or the icon's menu;
macOS: the menu bar icon; Chromebook: Menu).

## Light on slow computers

By default imon uses **one processor core** and runs at a **lower priority**
than your programs (Windows: *below normal*; Chromebook / Linux: *nice 10*),
so the mouse, the keyboard and the programs you work with always come first.
The checks themselves mostly wait for the network, so they are not slower;
only loading a long history when imon starts takes a little longer (about 10
seconds for a year of checks of 6 sites - 3 million checks - instead of 2-3
seconds with every core). Measured with that year of history and a check
every 30 seconds, monitoring then uses about 0.2 % of one core, and under 1 %
while the window is open. To use every core, untick **Options > Use only one
processor core** (or set `"cpu_cores": 0` in `settings.json`).

## Scheduled reports

**Schedule...** next to **Email...** makes what is shown automatically:

| Where | What is scheduled |
|---|---|
| Reports tab, top | the report (the figures of every category) |
| Reports tab, list of checks | the checks of the selected row, with its result filter |
| Incidents tab | the incidents of your websites |
| Recent checks tab | the recent checks, with the filters shown (address, result, error) |

The dialog starts with what is shown (the period and the filters of the
window) and asks: **Name** (it follows the repeat - *Every 4 hours: the
report* - until you type one); **Period** - *Yesterday, Today (so far), Last
hour, Last 24 hours, Last week (Monday to Sunday), This week (so far), Last
7 days, Last month, This month (so far), Last 30 days, All time* (worked out
each time it runs; the dialog says what each run covers), **Last ...** - any
number of *minutes, hours, days, weeks, months* or *years* before each run
(the last 3 days, the last 90 minutes...) - or **From ... to ...** - two
dates and times, or from a date to *the time it runs*; **Repeat every** - a
number and *minutes, hours, days, weeks* or *months* (every 4 hours, every 2
weeks, every 3 months...; at least every 5 minutes) from the **first run**
(a date and time): the next runs follow from it and keep its time of day
(every month on the 31st uses the last day of shorter months); **Next
runs** shows the next three; **Files** - PDF and CSV, PDF or CSV;
**Email them** - *To* (one or more addresses) and *Subject*; **Save them in
a folder** - *Folder* (*Choose the folder and name...*), *File name*, and
**Replace a file with the same name** (otherwise " (2)", " (3)"... is
added). **Save**, or **Save and run now**.

In the subject and the file name, `{name}` (the schedule), `{what}` (report,
checks-example.com, incidents, recent-checks), `{period}` (Yesterday, Last 3 days, *2026-11-01 00.00 to 2026-11-29 08.00*...),
`{from}` and `{to}` (the start and end of the period: `2026-11-27`, or
`2026-11-27 08.00`), `{date}` and `{time}` (when it runs) are replaced. The
default file name `imon-{what}-{from}-to-{to}` gives
`imon-report-2026-11-27-to-2026-11-28.pdf`, so the files of different periods
never replace each other; a name without dates with *Replace a file with
the same name* keeps one file, always the latest.

**File > Scheduled reports...** (Chromebook / macOS: **Menu > Scheduled
reports...**) lists them with their next run and what happened the last
time: **Edit...**, **Run now**, **Pause / resume**, **Delete** (schedules
made with 3.1 - every hour / day / weekday / month - keep running as they
were and are shown with *Repeat every* when edited). imon must be
running at the scheduled time; a run it missed is made the next time it runs
(once, for the latest period). Without the app (a server), `imon-cli
schedules run-due` from cron or Task Scheduler runs the due ones. A PDF of
checks holds the newest 5,000 rows; a CSV saved in a folder has every row,
one sent by email the newest 50,000.

## Keeping the history small

**Options > Keep history...** (Chromebook / macOS: **Menu > Keep
history...**): *Keep everything*, *Delete history older than ... months* or
*... years*. The dialog shows how much history there is (days, since when,
MB on disk). The days older than that are deleted at once (after a
confirmation) and then once a day. imon reads the history into memory when it
starts, so a smaller history starts faster and keeps every report quick.
`imon-cli forget --older-than 6mo` does the same from a terminal. New
installations keep 1 year; existing settings keep what `history_days` said.

## Clearing the statistics of a website

* **Clear history...** (Your websites / Reference sites tab) deletes every
  recorded check of the selected site. It stays monitored and its statistics
  start again from zero.
* **Remove...** asks whether to delete the history too (**Remove and delete its
  history**) or to keep it for past reports (**Remove, keep history**).
* **File > Delete history of removed sites...** deletes the checks of every
  site that is no longer monitored, in one go.

Deleting cannot be undone (copy the `history` folder first if you may want the
data back). The other sites' checks are not touched; the day files are
rewritten safely (a new file replaces the old one only when it is complete).

## How a website is checked

imon opens the address like a web browser does (it sends the same kind of
request headers as Google Chrome, keeps cookies and follows redirects) and
reads the page. A site is **up** when it answers with a status below 400.

Many sites protect themselves against automated programs (bot protection of
Akamai, Cloudflare...) and may answer **401, 403, 406 or 429** to a checker
although they work fine in a browser. Such an answer still proves that the
site is online, so imon counts it as **up** and marks it *"blocks bots"* /
*"site answers, but blocks automated checks"*. Errors that mean the page does
not work - 404, 500, 503, timeouts, connection or certificate errors - count
as **down**. To count 401/403/406/429 as down instead, set
`"blocked_counts_as_down": true` in `settings.json`.

## Your data: plain JSON files

Everything is kept in `%AppData%\imon` on Windows (menu **File > Open data
folder**), in `~/Library/Application Support/imon` on macOS and in
`~/.config/imon` on Chromebooks and Linux:

| File | Contents |
|---|---|
| `sites.json` | your websites and the reference sites (`interval_seconds` per website: its own interval; absent = with the internet) |
| `settings.json` | `interval_seconds` (the internet; default 300 = 5 minutes; 10 to 86400), `keep_history` (`"1y"`, `"6mo"`, `"90d"` or `"all"`), `schedules` (the scheduled reports), `timeout_seconds` (5), `history_days` (365; `0` keeps everything), `blocked_counts_as_down` (false), `user_agent` (empty: a regular browser), `cpu_cores` (1; `0` = every core), `web_port` (Chromebook / Linux window), `email` (the email settings: `provider` (gmail, outlook, yahoo... or empty for your own server), `auth` (`oauth` when signed in), `account`, `refresh_token_protected` (the sign-in, encrypted), `host`, `port`, `security` = `starttls` / `tls` / `none`, `username`, `password_protected` (encrypted), `from`, `to`, `schedule` = `""` / `daily` / `weekly`, `hour`, `last_sent`) |
| `oauth-clients.json` | optional: application IDs for "Sign in with Google / Microsoft" (see [docs/email-sign-in.md](docs/email-sign-in.md)) |
| `web.json`, `web-key`, `imon.lock` | macOS, Chromebook and Linux: the address and access key of the running window |
| `history\YYYY-MM-DD.jsonl` | every check, one file per day (UTC); each line is one check cycle, a period imon could not monitor (`"gap"`) or imon starting / stopping / changing the interval (`"event"`, with `"every"`: the check interval in seconds) |
| `heartbeat.json` | the last moment imon was seen running (rewritten every minute): after a power cut it tells when imon stopped |
| `speedtests.jsonl` | speed test results, one per line |
| `imon.log` | problems worth knowing about |

A history line looks like this:

```json
{"cycle":"5f1e...","results":[{"url":"https://www.google.com","at":"2026-11-27T06:42:52+00:00","status":200,"ms":23.3,"ok":true,"ref":true},
 {"url":"https://example.com","at":"2026-11-27T06:42:53+00:00","status":0,"ms":0,"ok":false,"error":"ConnectionError"}]}
{"event":{"type":"start","at":"2026-11-27T08:00:03+00:00","every":300}}
{"event":{"type":"stop","at":"2026-11-27T18:02:10+00:00","reason":"shutdown"}}
{"gap":{"from":"2026-11-27T18:02:10+00:00","to":"2026-11-28T07:55:41+00:00","reason":"The computer was shut down or restarted"}}
```

Writing a check only appends one line to the file of the day, so it stays fast
however long the history grows. When imon starts it reads the files into
memory and answers every report from memory. Days older than `history_days`
are deleted automatically (once a day) so the folder does not grow forever.
Uninstalling imon keeps the folder; delete it to remove your data.

## Command line (optional)

`imon-cli.exe` (in the zip and the installation folder; `imon-cli` on
Chromebooks and Linux) runs without a window and shares the data folder with
the app:

```bash
imon-cli guide                                   # the complete guide, with examples and their output
imon-cli guide --pdf imon-guide.pdf               # ... as a PDF with a table of contents
imon-cli schedules                               # the scheduled reports; schedules run "NAME" / run-due
imon-cli forget --older-than 12mo                # delete the days of history older than a year
imon-cli check                                   # is the internet up? (reference sites)
imon-cli check --url https://example.com         # plus your website(s)
imon-cli watch --url https://example.com --interval 300
imon-cli report                                  # last 24 hours
imon-cli report --period last-30d --json
imon-cli report --period last-6h                 # any number of hours (last-90min minutes, last-3d days, last-2w weeks, last-2mo months, last-1y years)
imon-cli report --since 2024-03-01T08:00 --until 2024-03-02
imon-cli report --period last-7d --detail https://example.com --result fail --pdf fails.pdf
imon-cli report --period yesterday --email        # email it (uses the app's email settings)
imon-cli export checks --output checks.csv        # every check as CSV (or --format pdf)
imon-cli export incidents --format pdf --output incidents.pdf
imon-cli export checks --period last-7d           # CSV to the terminal, e.g. for scripts
imon-cli export checks --url https://example.com --result fail --error "HTTP 503"
imon-cli export checks --result not-monitored     # the periods imon could not check, with their reasons
imon-cli export checks --period last-3d --result fail,not-monitored   # several results at once
imon-cli forget --url https://old.example.com     # delete the history of a website
imon-cli forget --removed                         # ... of every site no longer monitored
imon-cli speed --record
```

Exit codes of `check` / `report`: `0` all good, `1` one of your sites is down,
`2` the internet is down. `--data FOLDER` uses another data folder;
the SMTP password can also be given in the `IMON_SMTP_PASSWORD` environment
variable (on macOS and Linux, which have no Windows encryption, use it or the
plain `"password"` key in the `email` part of `settings.json`);
`imon-cli <command> -h` lists every option. The command line also runs on
macOS (download `imon-cli-<version>-macos.tar.gz`).

Real examples with their output: [docs/command-line-examples.md](docs/command-line-examples.md).

On Chromebooks, Linux and macOS the `imon` command (on macOS:
`/Applications/imon.app/Contents/MacOS/imon`) also controls the app:
`imon` opens the window (starting imon in the background if needed),
`imon status` shows whether it runs and the address of its window,
`imon stop` stops it, and `imon serve` runs it in the foreground (this is
what the automatic start, a systemd user service, runs).

## How often imon checks

**Check the internet every** (top of the window) is how often the reference
sites are checked: a number and a unit - seconds, minutes or hours (5
minutes by default, at least once a day). **Each website** is checked with
the internet, or on its own schedule: *Your websites > Check every...*
(*Every 1 hour*, for example; *Use this for every website* applies it to all
of them). The table shows it in the *Check every* column. Whenever a
website is checked, the reference sites are checked with it, so its failures
can always be told from internet outages; missed checks (below) follow each
website's interval. Checking every site takes time - each check
waits up to its time-out (5 seconds) for an answer - so imon refuses an
interval shorter than is safe on this computer: at least 10 seconds, twice
the time-out, and half again as long as the last check of every site took.
It tells you the minimum when you type less.

imon never forces checks to catch up: when a check finishes late (a slow
network, a busy computer), the next one waits at least a fifth of the
interval instead of starting at once. If a check could not run on time at
all, that time is recorded as *not monitored* (see below), not guessed.

## Missed checks and the shares of UP / DOWN / INCONCLUSIVE

imon checks on a schedule, so it knows every check that *should* have been
made. A check that did not come within half an interval after it was due is
a **missed check**: imon was closed, the computer was off or asleep, there
was no network... Missed checks are **NOT MONITORED**: they are listed, with
their reason, in the list of checks of each report row, counted as
inconclusive in the shares of the reports, and never counted as up or
down. Example - checks every 5 minutes,
imon closed at 16:54 and opened again at 17:14:

| Time | Internet | Note |
|---|---|---|
| 17:14:02 | UP | |
| 17:09:02 | NOT MONITORED | Not checked: imon was closed |
| 17:04:02 | NOT MONITORED | Not checked: imon was closed |
| 16:59:02 | NOT MONITORED | Not checked: imon was closed |
| 16:54:02 | UP | |

Every report (window, PDF, email, `imon-cli report`) starts with the shares
of all the checks that were due in the period, so you see at once how much
of it was really monitored:

```
Internet checks: UP 98.96% · DOWN 0.00% · INCONCLUSIVE 1.04% of 288 checks due (3 NOT MONITORED: imon was not checking)
Website checks: OK 97.92% · FAIL 1.04% · INCONCLUSIVE 1.04% of 576 checks due (6 NOT MONITORED: imon was not checking)
```

The list of checks of a row shows the same shares for that row
(*"Of 288 checks in this period: UP 285 (98.96%) · DOWN 0 (0.00%) ·
INCONCLUSIVE 3 (1.04%, 3 NOT MONITORED: imon was not checking)"*) and can be
filtered with **Result**: tick *NOT MONITORED* for the missed checks,
*INCONCLUSIVE* for the checks made that tell nothing (the internet was down,
this computer blocked them), or both - or any other results together. The interval in effect
is recorded when imon starts and whenever you change it, so missed checks
follow it. Nothing is missed before the first check of a site, after a site
was removed, or before the window starts. For histories recorded by imon
3.0 (which did not record the interval) the usual spacing of the checks is
used, and only inside the periods it recorded as not monitored; older
histories are left as they are. The report CSV has a `missed_checks` column; the CSV and PDF of
a list of checks include the missed ones (`NOT_MONITORED`, *Not checked:
reason*).

## When imon could not monitor

A monitor that silently stops gives wrong reports: a website that was never
checked is not "up". imon therefore also records the periods when it could
not check, with the reason, as **not monitored**. They appear in *Recent
checks* (Result: **NOT MONITORED**, address *(all sites)*), in the CSV
(`NOT_MONITORED`) and at the end of the report PDF; the reports show the
total time not monitored with its reasons, and leave it out of every figure
(inconclusive: neither up nor down, and the state before a gap does not
carry over it).

| Reason shown | How imon knows |
|---|---|
| imon was closed | **Exit imon** / **Quit** / **Stop imon** (and Ctrl+C for `imon-cli watch`): imon records it when it stops |
| imon was being updated or reinstalled | the installer closed imon |
| imon was uninstalled | the uninstaller closed imon (shown if it is installed again later) |
| The computer was shut down or restarted / The user signed out of the computer | Windows told imon while ending the session |
| imon was stopped by the system (shutdown, restart or sign-out) | macOS, Linux and Chromebooks: the system stopped imon (SIGTERM) |
| The computer was turned off or restarted (a power cut, a forced shutdown or a system failure) | nothing was recorded, and the computer started after imon was last seen running |
| imon was not running (it was ended without being closed, or it failed) | nothing was recorded, same computer start (e.g. ended with Task Manager) |
| The computer was asleep (sleep or hibernation) | Windows tells imon when it goes to sleep and wakes up; elsewhere imon sees its clock jump while its own time stood still |
| imon could not check on time (the computer was too busy, or imon was paused) | a check started more than one interval late while the computer was awake |
| The computer was not connected to any network | before each check imon asks the system for a route to the internet (nothing is sent; a proxy counts as connected) and waits up to 20 seconds for one; without it nothing is checked |
| A security program on this computer blocked imon's connections (firewall or antivirus); running here: ... | every check of a cycle was refused by this computer itself ("access denied" before anything was sent); imon names the security programs it finds running |

A single check refused by this computer (the others worked) is recorded as
**INCONCLUSIVE** with the note *blocked by this computer*, not as a failure
of the site. After upgrading from imon 2 the first period is shown as *"imon
was not running (the imon version used then did not record why)"*.

## How the internet state is decided

Every monitoring cycle checks all reference sites and all of your sites and
tags the results with a cycle id. For a cycle the internet is **UP** if at
least one reference site responded with HTTP < 400, **DOWN** if none did.

A failed check of one of *your* sites counts as downtime (and opens an
incident) only in cycles where the internet was UP. Otherwise it is
**inconclusive**: shown separately, excluded from uptime, and the site's state
becomes UNKNOWN until the next conclusive check. Reference sites are never
inconclusive - their own history tells how reliable your connection is.

## Reports: the two measures

Both are computed over the selected period, for the **Internet** (one measure
per check cycle; an outage is a cycle where no reference site answered) and
for each of your websites:

1. **Time without incidents (%)** - time-based, not check-based. Each
   conclusive check's state holds until the next conclusive check; the
   timeline is clipped to the period (a check just before the period supplies
   the initial state, an ongoing incident runs until now).
   `100 × (observed − time in incidents) / observed`.
2. **Incidents / measures without incidents** - the incidents that overlap the
   period next to the number of successful measures, plus the rate per 1000 OK
   measures.

Inconclusive checks never count as incidents or downtime. Periods not
monitored are left out of the observed time: the state before a gap does
not carry over it, and the timeline starts again at the first check after it.

## Building from source

imon is written in Go using only the standard library (no third-party
modules). Every download except the macOS app can be built on any computer
without a C compiler; the macOS app's menu bar icon uses Apple's Cocoa
framework (`internal/tray`, cgo), so `imon.app` is built on a Mac (the
release workflow does it on GitHub's macOS machines):

```bash
go test ./...                # tests
go run ./cmd/imon-cli --help # the command line
go run ./tools/release       # all downloads into dist/
```

On Windows, `go build -ldflags -H=windowsgui ./cmd/imon` builds the app
(`go run ./tools/release -targets windows` also embeds the icon, version
details and the manifest that gives the modern look and sharp text on
high-DPI screens). The Windows user interface talks directly to the Windows
API (`internal/gui`, `internal/win32`). The Chromebook / Linux app
(`internal/webui`) is a small local web server with an embedded page (plain
HTML, CSS and JavaScript, no frameworks) that only answers on this computer,
protected by an access key. Both show what `internal/view` computes and use
`internal/service` for the monitoring, the settings and email. The installer
is compiled from `packaging/windows/imon.iss` with
[Inno Setup](https://jrsoftware.org/isinfo.php) (`ISCC /DAppVersion=<v>
packaging\windows\imon.iss`, or set `IMON_ISCC` to the compiler and the
release tool runs it); the `.deb` packages for Chromebooks and Linux are
written by the release tool itself.

| Package | Contents |
|---|---|
| `internal/monitor` | checks, the JSON history, reports (the numbers) |
| `internal/view` | what the windows show: table rows, banners, texts |
| `internal/service` | one running imon: settings, monitoring loop, checks, email, processor limits |
| `internal/mailer`, `internal/oauth` | sending email (SMTP, Gmail API, Microsoft Graph) and signing in with the providers |
| `internal/gui`, `internal/win32` | the Windows window and its notification area icon |
| `internal/tray` | the macOS menu bar icon (Cocoa, cgo) |
| `internal/webui` | the Chromebook / Linux / macOS window and the `imon` launcher (macOS: start at login) |
| `internal/cli` | the command line |

### Publishing a release

```bash
git tag v3.2.0
git push origin v3.2.0
```

GitHub Actions (`.github/workflows/release.yml`) runs the tests on Windows,
macOS and Linux, builds the Windows zips and installer, the Chromebook /
Linux packages and the command-line archives, and publishes them with
checksums and download instructions as a draft GitHub release (check it, then publish it). No code-signing
certificate is needed; *Run workflow* on the Actions tab builds everything
without publishing. To include "Sign in with Google / Microsoft", add the
application IDs as repository secrets first (see
[docs/email-sign-in.md](docs/email-sign-in.md)).

## License

imon is free software released under the MIT License. Copyright (c) 2026 Alejandro Castaneda. See the `LICENSE` file.
