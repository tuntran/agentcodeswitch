package usage

import "strings"

// Rates are USD per million tokens.
//
// THIS IS THE ONLY FILE IN THE REPOSITORY THAT CONTAINS PRICE NUMBERS.
//
// Looked up 2026-08-22 at https://platform.claude.com/docs/en/about-claude/pricing
// Do not copy figures from another project's table: the one this feature was
// ported from was wrong in three places -- it had no claude-opus-5 at all, it
// still carried a sonnet-5 price increase that Anthropic cancelled, and it
// refused to price fast mode which does have a published rate.
type Rates struct {
	Input  float64
	Output float64
}

// Anthropic derives every cache rate from the base input rate. A tier that breaks
// these ratios means the pricing source was misread, and pricingRatios_test locks
// them down.
const (
	cacheWrite5mMult = 1.25
	cacheWrite1hMult = 2.0
	cacheReadMult    = 0.1
)

// USOnlyMultiplier applies to every token category when inference_geo is "us".
const USOnlyMultiplier = 1.1

// WebSearchUSDPer1000 is billed on top of tokens.
const WebSearchUSDPer1000 = 10.0

var (
	fable  = Rates{10, 50}
	opus   = Rates{5, 25}
	opus41 = Rates{15, 75}
	sonnet = Rates{3, 15}
	// Sonnet 5 launched at $2/$10 as introductory pricing through 2026-08-31. That
	// became the standard price; the increase to $3/$15 on 2026-09-01 was cancelled.
	// A date window here would silently start overcharging by 50% on 1 September.
	sonnet5 = Rates{2, 10}
	haiku45 = Rates{1, 5}
	haiku35 = Rates{0.80, 4}
)

// standardRates maps a normalised model name to its rate.
//
// Every entry is unbounded in time. There is deliberately no effective-window
// machinery: no model needs one today, and inventing one invites exactly the bug
// described above. When a price does change, add the window then -- with the old
// rate preserved, because this feature is historical accounting.
var standardRates = map[string]Rates{
	"claude-fable-5":  fable,
	"claude-mythos-5": fable,
	"claude-opus-5":   opus,
	"claude-opus-4-8": opus,
	"claude-opus-4-7": opus,
	"claude-opus-4-6": opus,
	"claude-opus-4-5": opus,
	"claude-opus-4-1": opus41,
	"claude-opus-4":   opus41,
	"claude-sonnet-5": sonnet5,
	// 4-6 and 4-5 stay at the older $3/$15; only Sonnet 5 moved.
	"claude-sonnet-4-6": sonnet,
	"claude-sonnet-4-5": sonnet,
	"claude-sonnet-4":   sonnet,
	"claude-haiku-4-5":  haiku45,
	"claude-haiku-3-5":  haiku35,
}

// fastRates is the research-preview premium tier. Only these two models have one;
// 4.7 rejects speed=fast outright and 4.6 silently runs at standard speed.
var fastRates = map[string]Rates{
	"claude-opus-5":   fable,
	"claude-opus-4-8": fable,
}

// RatesFor returns the rate for a record, or false when acs must not guess.
//
// Refusing beats guessing everywhere here. An unknown model, an unknown service
// tier and an unmodelled cache tier all mean the same thing: this usage is real
// but its price is not known, and reporting $0.00 for it would be a lie that
// looks like a fact.
func RatesFor(r Record) (Rates, bool) {
	if r.Unpriceable {
		return Rates{}, false
	}
	// Only the standard tier is modelled. Priority tier and anything Anthropic adds
	// later must not fall through to standard rates.
	if r.ServiceTier != "" && r.ServiceTier != "standard" {
		return Rates{}, false
	}
	table := standardRates
	if r.Speed == "fast" {
		table = fastRates
	}
	rates, ok := table[r.Model]
	if !ok {
		return Rates{}, false
	}
	if geoMultiplier(r.InferenceGeo) != 1 {
		rates.Input *= USOnlyMultiplier
		rates.Output *= USOnlyMultiplier
	}
	return rates, true
}

// geoMultiplier is 1.1 for US-pinned inference and 1 otherwise.
//
// "not_available" and "" both appear in real transcripts and both mean "not
// pinned". Only the explicit "us" costs more.
func geoMultiplier(geo string) float64 {
	if strings.EqualFold(geo, "us") {
		return USOnlyMultiplier
	}
	return 1
}

// Cost returns a record's API-equivalent cost in USD, or nil when it cannot be
// priced without guessing.
func Cost(r Record) *float64 {
	rates, ok := RatesFor(r)
	if !ok {
		return nil
	}
	const perToken = 1e6
	total := float64(r.InputTokens)*rates.Input/perToken +
		float64(r.OutputTokens)*rates.Output/perToken +
		float64(r.CacheWrite5m)*rates.Input*cacheWrite5mMult/perToken +
		float64(r.CacheWrite1h)*rates.Input*cacheWrite1hMult/perToken +
		float64(r.CacheReadTokens)*rates.Input*cacheReadMult/perToken
	// Web search is billed per search, not per token, and is not affected by the
	// model's rate.
	total += float64(r.WebSearches) * WebSearchUSDPer1000 / 1000
	return &total
}
