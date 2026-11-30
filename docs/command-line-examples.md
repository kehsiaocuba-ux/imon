# imon command line examples

`imon-cli` is the command line of imon: it runs without a window, shares the data folder with the app, and is made for scripts, servers, scheduled reports, exports and quick checks in a terminal. The examples below are real, with their output (the addresses were replaced by example ones).

* On Windows `imon-cli.exe` is installed next to `imon.exe` (choose **Add imon to the PATH** in the installer to type just `imon-cli` anywhere). The prompt `>` is Windows; on Linux and macOS the commands are the same.
* `imon-cli <command> -h` lists every option of a command. Exit codes of `check` and `report`: `0` all good, `1` one of your websites is down, `2` the internet is down (or an error).
* This text is the "Command line examples" chapter of the guide that comes with imon (`imon-cli guide "command line examples"`; in the app: Help > General, F1). A video of the same examples is installed with imon (installation folder and Start menu).

## Check now: is the internet up? is my website up?

```text
> imon-cli check --url https://www.example.com/ --url https://shop.example.com/
INTERNET: UP (3/3 reference sites reachable)
  [UP] https://www.google.com - 27.28ms
  [UP] https://www.cloudflare.com - 27.55ms
  [UP] https://www.microsoft.com - 30.95ms
YOUR WEBSITES:
  [UP] https://www.example.com/ - 28.01ms
  [DOWN] https://shop.example.com/ - HTTP 404
```

Exit code 1: one of your websites is down.

## Monitor without the app (a server, a Raspberry Pi...)

```text
> imon-cli watch --url https://www.example.com/ --url https://shop.example.com/ --interval 20
imon: 3 reference site(s), 2 of your website(s), checking every 20s, history -> %AppData%\imon
2026-11-28T10:45:41+00:00 [UP] https://www.google.com - 12.89ms
2026-11-28T10:45:41+00:00 [UP] https://www.cloudflare.com - 25.57ms
2026-11-28T10:45:41+00:00 [UP] https://www.microsoft.com - 13.72ms
2026-11-28T10:45:41+00:00 [UP] https://www.example.com/ - 27.21ms
2026-11-28T10:45:41+00:00 [DOWN] https://shop.example.com/ - HTTP 404
2026-11-28T10:46:01+00:00 [UP] https://www.google.com - 34.40ms
...
```

Stopped (Ctrl+C) and started again later, it records the time it was not running:

```text
imon: not monitored from 2026-11-28T10:46:21+00:00 to 2026-11-28T10:47:38+00:00: imon was closed
imon: 3 reference site(s), 2 of your website(s), checking every 20s, history -> %AppData%\imon
```

## Report of the last hour (text)

```text
> imon-cli report --period last-1h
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
```

The report first shows the current state of every site, then the report of the period: 3 checks were missed while imon was closed - the shares at the top tell it at once.

## Every check of the internet in the period (the missed ones included)

```text
> imon-cli report --period last-1h --detail internet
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
```

## Only the checks of one website missed while imon was not checking

```text
> imon-cli report --period last-1h --detail https://shop.example.com/ --result not-monitored
imon detailed report - https://shop.example.com/ - 3 check(s) with result NOT MONITORED, 2026-11-28T09:48:06+00:00 -> 2026-11-28T10:48:06+00:00
Checks in this window: OK 0.00%  FAIL 62.50%  INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)
TIME                      RESULT         HTTP    LATENCY  ERROR              INTERNET
2026-11-28T10:47:21+00:00 NOT MONITORED     -          -  Not checked: imon was closed -
2026-11-28T10:47:01+00:00 NOT MONITORED     -          -  Not checked: imon was closed -
2026-11-28T10:46:41+00:00 NOT MONITORED     -          -  Not checked: imon was closed -
```

## Several results at once, any number of minutes, days or weeks

```text
> imon-cli report --period last-3d --detail https://shop.example.com/ --result fail,not-monitored
> imon-cli export checks --period last-90min --result fail,inconclusive --output last-90-minutes.csv
> imon-cli export checks --period last-2w --result not-monitored
```

## Reports for programs and files

```text
> imon-cli report --period last-30d --json > report.json
> imon-cli report --period yesterday --pdf yesterday.pdf
> imon-cli report --period last-3mo --detail internet --result down --pdf outages.pdf
> imon-cli report --since 2026-11-01 --until 2026-11-15T12:00 --url https://www.example.com/
```

## Export the failed checks of a website (CSV on the screen, or --output FILE)

```text
> imon-cli export checks --url https://shop.example.com/ --result fail
checked_at,url,kind,result,http_status,latency_ms,error,cycle,until
2026-11-28T10:45:41+00:00,https://shop.example.com/,user,FAIL,404,13.594,HTTP 404,8b29354af76e42d2867bf4570fdc69ce,
2026-11-28T10:46:02+00:00,https://shop.example.com/,user,FAIL,404,8.103,HTTP 404,70c54cb41736407c8dfe4a037e1bb838,
2026-11-28T10:46:21+00:00,https://shop.example.com/,user,FAIL,404,2.468,HTTP 404,1b6fb32b1ff04ba8846b31aa766c3d90,
2026-11-28T10:47:38+00:00,https://shop.example.com/,user,FAIL,404,2.837,HTTP 404,8944800a6bc44b50b459c9f1d51cd9d2,
2026-11-28T10:47:58+00:00,https://shop.example.com/,user,FAIL,404,2.092,HTTP 404,1e5d45c22a664c8dae1ef3381c8df69d,
```

## More exports

```text
> imon-cli export checks --output all-checks.csv
> imon-cli export checks --period last-7d --error "HTTP 503" --output 503.csv
> imon-cli export checks --result not-monitored       # when imon could not check, and why
checked_at,url,kind,result,http_status,latency_ms,error,cycle,until
2026-11-28T10:46:21+00:00,,imon,NOT_MONITORED,0,0.000,imon was closed,,2026-11-28T10:47:38+00:00
> imon-cli export incidents --format pdf --output incidents.pdf
imon-cli: wrote 1 incidents to incidents.pdf
```

## Clear the statistics of a website

```text
> imon-cli forget --url https://shop.example.com/
Deleted 5 check(s) of 1 site(s):
  https://shop.example.com/
> imon-cli forget --removed
Nothing to delete: every recorded check belongs to a monitored site.
```

## Delete the history older than a year (the app does it by itself: Keep history)

```text
> imon-cli forget --older-than 12mo
Deleted 14 day(s) of history older than 12 months (2025-11-29).
```

## Scheduled reports (created in the app: Schedule... next to Email...)

```text
> imon-cli schedules
Daily report  [3f9c1a2b7d4e]
  Every day at 08:00 (from 2026-11-29): the report (every category), yesterday, PDF and CSV - saved in C:\Users\you\Documents\imon reports
  next: Mon 2026-11-30 08:00, Tue 2026-12-01 08:00, Wed 2026-12-02 08:00
  last: 2026-11-29 08:55:18 saved C:\Users\you\Documents\imon reports\imon-report-2026-11-28-to-2026-11-29.pdf, C:\Users\you\Documents\imon reports\imon-report-2026-11-28-to-2026-11-29.csv
Failures every 4 hours  [8a1b2c3d4e5f]
  Every 4 hours from 2026-11-29 08:00: the recent checks (only FAIL or NOT MONITORED), last 3 days, CSV - saved in C:\Users\you\Documents\imon reports
  next: Sun 2026-11-29 12:00, 16:00, 20:00
> imon-cli schedules run "Daily report"
Daily report: saved C:\Users\you\Documents\imon reports\imon-report-2026-11-28-to-2026-11-29.pdf, C:\Users\you\Documents\imon reports\imon-report-2026-11-28-to-2026-11-29.csv
```

## The guide as PDF (with a table of contents)

```text
> imon-cli guide --pdf imon-guide.pdf
imon-cli: wrote the guide to imon-guide.pdf
```

## Internet speed (your figures will differ)

```text
> imon-cli speed --record
INTERNET SPEED: Download 94.67 Mbps · Upload 17.88 Mbps · Ping 14.2 ms  (measured 2026-11-28T10:48:19+00:00, 6.4s)
  ping www.google.com                           14.2 ms
  ping www.cloudflare.com                       11.8 ms
  ping www.microsoft.com                        19.5 ms
```

## Version

```text
> imon-cli version
imon 3.2.0
```
