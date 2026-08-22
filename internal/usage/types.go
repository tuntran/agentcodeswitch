// Package usage measures token consumption and API-equivalent cost from the
// Claude Code transcripts under a config dir's projects/ directory.
//
// It is pure Go with no UI dependency. The CLI and the Wails app both go through
// here, which is what keeps them from drifting apart -- the same rule that
// internal/quota lives by.
//
// Everything in this package is READ-ONLY on disk. One of its sources is
// ~/.claude, which belongs to Claude Code rather than to acs.
package usage

import "time"

// SchemaVersion is the version of the JSON that `acs usage --json` prints. It is a
// contract: user scripts and the desktop UI both read it, so changing the shape
// without bumping this breaks them silently.
const SchemaVersion = 1

// Record is one assistant response's usage, after parsing and before aggregation.
//
// Cost is computed per record rather than per bucket. The rate depends on Speed,
// ServiceTier and InferenceGeo, and none of those survive the aggregation key
// (date x project x model) -- so aggregating first and pricing afterwards prices
// the wrong thing.
type Record struct {
	// MessageID and RequestID form the dedupe key. RequestID is empty on 55% of
	// records in the default source (all non-Anthropic), which is why it is a
	// component of the key rather than the whole of it.
	MessageID string
	RequestID string
	Timestamp time.Time
	// Date is the UTC calendar day, which is what price windows compare against.
	Date string
	// Model is normalised: no "[1m]" suffix, no date suffix, no vendor prefix.
	Model string
	// RawModel is the string as written, kept so a report can show what was
	// actually there rather than what this package made of it.
	RawModel string
	CWD      string

	InputTokens     int
	OutputTokens    int
	CacheWrite5m    int
	CacheWrite1h    int
	CacheReadTokens int
	// WebSearches bills separately from tokens, at $10 per 1000.
	WebSearches int

	Speed        string
	ServiceTier  string
	InferenceGeo string
	// Unpriceable marks a record whose cache_creation carries a tier this package
	// does not model. Its tokens still count; its cost must not be guessed.
	Unpriceable bool
}

// BillableTokens is input + output + cache writes.
//
// Cache reads are excluded on purpose: they run an order of magnitude above every
// other count and would swamp the total. They are reported separately.
func (r Record) BillableTokens() int {
	return r.InputTokens + r.OutputTokens + r.CacheWrite5m + r.CacheWrite1h
}

// Stats is one aggregation bucket.
type Stats struct {
	InputTokens     int `json:"inputTokens"`
	OutputTokens    int `json:"outputTokens"`
	CacheWrite      int `json:"cacheWrite"`
	CacheRead       int `json:"cacheRead"`
	Requests        int `json:"requests"`
	UnpricedRequest int `json:"unpricedRequests"`
	UnpricedTokens  int `json:"unpricedTokens"`
	// CostUSD accumulates only priced records, so it stays a real number even in a
	// partly priced bucket. Cost() is what turns "nothing here was priced" into nil.
	CostUSD float64 `json:"-"`
}

// Billable is input + output + cache writes.
func (s Stats) Billable() int { return s.InputTokens + s.OutputTokens + s.CacheWrite }

// Cost returns the bucket's cost, or nil when nothing in it could be priced.
//
// A zeroed cost would read as "$0.00 spent" instead of "not priced". A partly
// priced bucket keeps its real subtotal. This is the same invariant
// internal/quota holds for utilisation: unknown must not render as zero.
func (s Stats) Cost() *float64 {
	if s.Requests > 0 && s.UnpricedRequest == s.Requests {
		return nil
	}
	c := s.CostUSD
	return &c
}

func (s *Stats) add(r Record, cost *float64) {
	s.InputTokens += r.InputTokens
	s.OutputTokens += r.OutputTokens
	s.CacheWrite += r.CacheWrite5m + r.CacheWrite1h
	s.CacheRead += r.CacheReadTokens
	s.Requests++
	if cost == nil {
		s.UnpricedRequest++
		s.UnpricedTokens += r.BillableTokens()
		return
	}
	s.CostUSD += *cost
}
