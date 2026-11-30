package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// Alert tells that the internet or one of the user's websites went down or
// came back (shown as a notification when Settings.Notifications is on).
type Alert struct {
	Title string
	Text  string
	Down  bool // a problem (not a recovery)
}

// alertState remembers the last known states to notice changes.
type alertState struct {
	started  bool
	internet bool
	since    time.Time // of the internet state
	sites    map[string]bool
	down     map[string]time.Time // since when a website is down
}

// observe looks at the results of one check cycle and sends alerts for
// what changed. The first cycle after the start only reports problems.
func (c *Core) observe(results []monitor.Result) {
	if len(results) == 0 || c.Store == nil {
		return
	}
	kinds, _ := c.Store.SiteKinds()
	refs, refsUp := 0, 0
	for _, r := range results {
		if kinds[r.URL] == monitor.KindReference {
			refs++
			if r.Available {
				refsUp++
			}
		}
	}
	now := time.Now()
	var alerts []Alert
	c.mu.Lock()
	st := &c.alerts
	if st.sites == nil {
		st.sites, st.down = map[string]bool{}, map[string]time.Time{}
	}
	if refs > 0 {
		up := refsUp > 0
		switch {
		case !st.started && !up:
			alerts = append(alerts, Alert{"Internet is DOWN", "None of the reference sites answers. Failed checks of your websites count as inconclusive until it is back.", true})
		case st.started && st.internet && !up:
			alerts = append(alerts, Alert{"Internet is DOWN", "None of the reference sites answers since " + now.Format("15:04") + ".", true})
		case st.started && !st.internet && up:
			alerts = append(alerts, Alert{"Internet is back UP", "It was down for " + duration(now.Sub(st.since)) + ".", false})
		}
		if !st.started || st.internet != up {
			st.since = now
		}
		st.internet = up
	}
	var newlyDown []string
	for _, r := range results {
		if kinds[r.URL] != monitor.KindUser || (refs > 0 && refsUp == 0) || (refs == 0 && !st.internet && st.started) {
			continue // inconclusive while the internet is down
		}
		was, known := st.sites[r.URL]
		switch {
		case !r.Available && (!known || was):
			st.down[r.URL] = now
			if st.started || !known {
				newlyDown = append(newlyDown, r.URL+" ("+reason(r)+")")
			}
		case r.Available && known && !was:
			alerts = append(alerts, Alert{"Website back UP", r.URL + " answers again after " + duration(now.Sub(st.down[r.URL])) + ".", false})
			delete(st.down, r.URL)
		}
		st.sites[r.URL] = r.Available
	}
	st.started = true
	c.mu.Unlock()
	switch len(newlyDown) {
	case 0:
	case 1:
		alerts = append(alerts, Alert{"Website DOWN", newlyDown[0], true})
	default:
		alerts = append(alerts, Alert{fmt.Sprintf("%d websites DOWN", len(newlyDown)), strings.Join(newlyDown, "\n"), true})
	}
	if c.OnAlert == nil || !c.Settings().Notifications {
		return
	}
	for _, a := range alerts {
		c.OnAlert(a)
	}
}

func reason(r monitor.Result) string {
	switch {
	case r.Error != "":
		return r.Error
	case r.Status != 0:
		return fmt.Sprintf("HTTP %d", r.Status)
	}
	return "no answer"
}

func duration(d time.Duration) string {
	if d < time.Minute {
		return "less than a minute"
	}
	return monitor.FormatDuration(d.Round(time.Minute).Seconds())
}
