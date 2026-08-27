package main

import (
	"sync"
	"time"

	"github.com/tuntran/agentcodeswitch/internal/usage"
)

// The usage half of the binding layer, in its own file because app.go is at 183
// of the 200 non-blank lines scripts/check-file-size.sh allows. Same split, same
// reason, as profileview.go against views.go.
//
// No business rules live here. Which tokens are billable, which model has no
// price, how a worktree folds into its project -- all of that is internal/usage,
// so `acs usage` and this tab cannot disagree.

// SourceView is one entry in the source dropdown.
type SourceView struct {
	Name string `json:"name"`
	// Foreign marks a root acs does not own, so the UI can say so. ~/.claude
	// belongs to Claude Code.
	Foreign bool `json:"foreign"`
	Exists  bool `json:"exists"`
}

// usageCacheTTL bounds how stale a cached report may be.
//
// Without it a window left open overnight keeps answering with the day it was
// started on, and "Hôm nay" reports an empty day that has hours of traffic in it.
const usageCacheTTL = time.Minute

// usageCache holds the last report per source, for usageCacheTTL.
//
// A cold scan of the largest corpus measured is under two seconds, so there is no
// cache on disk -- an earlier design had one and it could not subtract duplicates
// that span two files. Keeping the result in memory is enough to make switching
// tabs instant without inventing an invalidation rule that can be wrong.
type usageCache struct {
	mu sync.Mutex
	// keyed by source name plus the options that change the answer
	reports map[string]cachedReport
	// now is a field so the test can move time without sleeping.
	now func() time.Time
}

type cachedReport struct {
	report usage.Report
	at     time.Time
}

func newUsageCache() *usageCache {
	return &usageCache{reports: map[string]cachedReport{}, now: time.Now}
}

func (c *usageCache) get(key string) (usage.Report, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.reports[key]
	if !ok || c.now().Sub(e.at) >= usageCacheTTL {
		return usage.Report{}, false
	}
	return e.report, true
}

func (c *usageCache) put(key string, r usage.Report) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reports[key] = cachedReport{report: r, at: c.now()}
}

// ListUsageSources returns every source the Usage tab can show.
func (a *App) ListUsageSources() ([]SourceView, error) {
	sources, err := usage.Sources()
	out := make([]SourceView, 0, len(sources))
	for _, s := range sources {
		out = append(out, SourceView{Name: s.Name, Foreign: s.Foreign, Exists: s.Exists})
	}
	// Both are returned: a broken profile entry is worth reporting without hiding
	// the sources that are fine.
	return out, err
}

// GetUsage scans one source and returns the whole report.
//
// The window is applied in the frontend rather than here: the report carries
// per-day buckets, and re-scanning 900 files every time someone clicks "7 ngày"
// would be two seconds of work to answer a question already on screen. raw does
// change the scan, so it is part of the cache key.
func (a *App) GetUsage(source string, raw, force bool) (usage.Report, error) {
	src, ok, err := usage.FindSource(source)
	if !ok {
		if err != nil {
			return usage.Report{}, err
		}
		return usage.Report{}, unknownSource(source)
	}
	key := source
	if raw {
		key += "|raw"
	}
	if !force {
		if cached, hit := a.usage.get(key); hit {
			return cached, nil
		}
	}
	report, err := usage.Scan(src, usage.Options{Raw: raw})
	if err != nil {
		return usage.Report{}, err
	}
	a.usage.put(key, report)
	return report, nil
}

// unknownSource is a named error so the frontend can show the list of valid
// names rather than a bare failure.
func unknownSource(name string) error {
	all, _ := usage.Sources()
	return &sourceError{name: name, available: usage.SourceNames(all)}
}

type sourceError struct {
	name      string
	available []string
}

func (e *sourceError) Error() string {
	return "unknown source " + e.name + " -- available: " + joinNames(e.available)
}

func joinNames(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += ", "
		}
		out += n
	}
	return out
}
