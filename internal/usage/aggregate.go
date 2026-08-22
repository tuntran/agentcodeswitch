package usage

import "sort"

// Window bounds a report in time. An empty bound means unlimited on that side.
type Window struct {
	Since string `json:"since,omitempty"`
	Until string `json:"until,omitempty"`
}

// Contains reports whether a UTC date falls inside the window.
func (w Window) Contains(date string) bool {
	if w.Since != "" && date < w.Since {
		return false
	}
	return w.Until == "" || date <= w.Until
}

// ModelStat is one model's slice of a bucket.
type ModelStat struct {
	Model string `json:"model"`
	Stats
	Cost *float64 `json:"cost"`
}

// ProjectStat is one project.
type ProjectStat struct {
	Project string `json:"project"`
	// FoldedFrom is how many distinct cwd values were merged into this project. 1
	// means nothing was merged. The UI shows it so folding is never silent.
	FoldedFrom int `json:"foldedFrom"`
	Stats
	Cost   *float64    `json:"cost"`
	Models []ModelStat `json:"models"`
}

// DateStat is one UTC day.
type DateStat struct {
	Date string `json:"date"`
	Stats
	Cost *float64 `json:"cost"`
}

// Report is the whole answer for one source and window.
type Report struct {
	SchemaVersion int    `json:"schemaVersion"`
	Source        string `json:"source"`
	GeneratedAt   string `json:"generatedAt"`
	Window        Window `json:"window"`
	Raw           bool   `json:"raw"`

	Summary Stats    `json:"summary"`
	Cost    *float64 `json:"cost"`
	// UnpricedModels names the models whose cost acs refused to guess.
	UnpricedModels []string      `json:"unpricedModels"`
	ByDate         []DateStat    `json:"byDate"`
	ByProject      []ProjectStat `json:"byProject"`
	ByModel        []ModelStat   `json:"byModel"`

	// FilesScanned and RecordsKept describe the scan itself.
	FilesScanned int `json:"filesScanned"`
	RecordsKept  int `json:"recordsKept"`
	// SkippedLines counts lines that could not be parsed. Non-zero is worth
	// showing rather than swallowing.
	SkippedLines int `json:"skippedLines"`
	// AdvisorIterations counts a kind of nested usage that would need its own
	// model attribution. Zero everywhere so far; reported so it cannot start
	// happening unnoticed.
	AdvisorIterations int `json:"advisorIterations"`
}

// aggregate turns deduplicated records into a report body.
func aggregate(recs []Record, folder *Folder, w Window) (Stats, []DateStat, []ProjectStat, []ModelStat, []string) {
	var summary Stats
	dates := map[string]*Stats{}
	models := map[string]*Stats{}
	projects := map[string]*Stats{}
	projectModels := map[string]map[string]*Stats{}
	foldedFrom := map[string]map[string]bool{}
	unpriced := map[string]bool{}

	for _, r := range recs {
		if !w.Contains(r.Date) {
			continue
		}
		cost := Cost(r)
		if cost == nil {
			unpriced[r.RawModel] = true
		}
		proj := folder.Fold(r.CWD)

		summary.add(r, cost)
		bucket(dates, r.Date).add(r, cost)
		bucket(models, r.RawModel).add(r, cost)
		bucket(projects, proj).add(r, cost)
		if projectModels[proj] == nil {
			projectModels[proj] = map[string]*Stats{}
		}
		bucket(projectModels[proj], r.RawModel).add(r, cost)
		if foldedFrom[proj] == nil {
			foldedFrom[proj] = map[string]bool{}
		}
		foldedFrom[proj][r.CWD] = true
	}

	return summary, dateStats(dates), projectStats(projects, projectModels, foldedFrom),
		modelStats(models), sortedKeys(unpriced)
}

func bucket(m map[string]*Stats, key string) *Stats {
	s, ok := m[key]
	if !ok {
		s = &Stats{}
		m[key] = s
	}
	return s
}

// dateStats sorts ascending: a time series is read left to right.
func dateStats(m map[string]*Stats) []DateStat {
	out := make([]DateStat, 0, len(m))
	for d, s := range m {
		out = append(out, DateStat{Date: d, Stats: *s, Cost: s.Cost()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// projectStats sorts by billable tokens descending, which is the ranking the
// feature exists to produce.
func projectStats(m map[string]*Stats, byModel map[string]map[string]*Stats,
	folded map[string]map[string]bool) []ProjectStat {
	out := make([]ProjectStat, 0, len(m))
	for p, s := range m {
		out = append(out, ProjectStat{
			Project:    p,
			FoldedFrom: len(folded[p]),
			Stats:      *s,
			Cost:       s.Cost(),
			Models:     modelStats(byModel[p]),
		})
	}
	sortByBillable(out, func(i int) Stats { return out[i].Stats })
	return out
}

func modelStats(m map[string]*Stats) []ModelStat {
	out := make([]ModelStat, 0, len(m))
	for name, s := range m {
		out = append(out, ModelStat{Model: name, Stats: *s, Cost: s.Cost()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Billable() != out[j].Billable() {
			return out[i].Billable() > out[j].Billable()
		}
		return out[i].Model < out[j].Model
	})
	return out
}

// sortByBillable orders descending, breaking ties by name so output is stable.
func sortByBillable(out []ProjectStat, at func(int) Stats) {
	sort.Slice(out, func(i, j int) bool {
		if at(i).Billable() != at(j).Billable() {
			return at(i).Billable() > at(j).Billable()
		}
		return out[i].Project < out[j].Project
	})
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
