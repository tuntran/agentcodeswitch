package usage

import (
	"math"
	"testing"
)

// near compares money to well under a cent per million tokens.
func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func rec(model string, in, out int) Record {
	return Record{Model: model, RawModel: model, InputTokens: in, OutputTokens: out}
}

// The source project this feature was ported from has no claude-opus-5 entry at
// all, and that model is 56% of a real corpus. Losing it again would report more
// than half of all usage as unpriced.
func TestOpus5IsPriced(t *testing.T) {
	c := Cost(rec("claude-opus-5", 1_000_000, 1_000_000))
	if c == nil {
		t.Fatal("claude-opus-5 has no price")
	}
	if want := 30.0; *c != want {
		t.Fatalf("opus-5 1M in + 1M out = %v, want %v", *c, want)
	}
}

// Sonnet 5's $2/$10 launch price was announced as introductory through
// 2026-08-31, then made permanent; the increase to $3/$15 was cancelled. A ported
// price table still carrying that window starts overcharging by 50% on 1
// September without anyone touching the code.
func TestSonnet5IsTwoAndTenOnEveryDate(t *testing.T) {
	for _, date := range []string{"2026-01-01", "2026-08-31", "2026-09-01", "2027-06-01"} {
		r := rec("claude-sonnet-5", 1_000_000, 1_000_000)
		r.Date = date
		c := Cost(r)
		if c == nil {
			t.Fatalf("%s: sonnet-5 unpriced", date)
		}
		if want := 12.0; *c != want {
			t.Fatalf("%s: sonnet-5 = %v, want %v (2/10, not 3/15)", date, *c, want)
		}
	}
}

func TestFastMode(t *testing.T) {
	fast := rec("claude-opus-5", 1_000_000, 0)
	fast.Speed = "fast"
	c := Cost(fast)
	if c == nil || *c != 10.0 {
		t.Fatalf("opus-5 fast input = %v, want 10 (not the 5 standard rate)", c)
	}

	// Fast mode does not exist on Sonnet 5. Pricing it at the standard rate would
	// invent a number for a request that cannot happen.
	bad := rec("claude-sonnet-5", 1_000_000, 0)
	bad.Speed = "fast"
	if Cost(bad) != nil {
		t.Fatal("sonnet-5 with speed=fast should be unpriced")
	}
}

func TestUnknownModelIsUnpricedNotGuessed(t *testing.T) {
	for _, m := range []string{"gpt-5.6-sol", "<synthetic>", "claude-nonesuch-9"} {
		if c := Cost(rec(m, 1_000_000, 1_000_000)); c != nil {
			t.Fatalf("%s priced at %v, want unpriced", m, *c)
		}
	}
}

func TestSuffixesAndVendorPrefixResolve(t *testing.T) {
	for _, m := range []string{
		"claude-haiku-4-5-20251001", "claude-opus-4-8[1m]",
		"anthropic/claude-sonnet-4-5-20250929", "claude-opus-4-8[1m]",
	} {
		r := rec(NormalizeModel(m), 1_000_000, 0)
		if Cost(r) == nil {
			t.Fatalf("%s (normalised %q) is unpriced", m, NormalizeModel(m))
		}
	}
}

func TestUnknownServiceTierIsUnpriced(t *testing.T) {
	r := rec("claude-opus-5", 1_000_000, 0)
	r.ServiceTier = "priority"
	if Cost(r) != nil {
		t.Fatal("unknown service tier must not fall back to standard rates")
	}
	r.ServiceTier = "standard"
	if Cost(r) == nil {
		t.Fatal("standard tier should price")
	}
}

func TestUSInferenceGeoMultiplies(t *testing.T) {
	base := rec("claude-opus-5", 1_000_000, 0)
	us := base
	us.InferenceGeo = "us"
	global := base
	global.InferenceGeo = "not_available"

	bc, uc, gc := Cost(base), Cost(us), Cost(global)
	if bc == nil || uc == nil || gc == nil {
		t.Fatal("all three should price")
	}
	if *uc != *bc*USOnlyMultiplier {
		t.Fatalf("us geo = %v, want %v", *uc, *bc*USOnlyMultiplier)
	}
	if *gc != *bc {
		t.Fatalf("not_available must not multiply: %v vs %v", *gc, *bc)
	}
}

func TestWebSearchBillsPerSearch(t *testing.T) {
	r := rec("claude-opus-5", 0, 0)
	r.WebSearches = 3
	c := Cost(r)
	if c == nil || *c != 0.03 {
		t.Fatalf("3 searches = %v, want 0.03", c)
	}
}

func TestUnmodelledCacheTierRefusesToPrice(t *testing.T) {
	r := rec("claude-opus-5", 1_000_000, 0)
	r.Unpriceable = true
	if Cost(r) != nil {
		t.Fatal("a cache tier acs does not model must not be priced as if it were free")
	}
}

// Anthropic derives every cache rate from the base input rate. A future entry
// that breaks the ratio means the price source was misread.
func TestCacheRatiosHoldForEveryModel(t *testing.T) {
	for model := range standardRates {
		r := Record{Model: model, CacheWrite5m: 1_000_000}
		c5 := Cost(r)
		r = Record{Model: model, CacheWrite1h: 1_000_000}
		c1 := Cost(r)
		r = Record{Model: model, CacheReadTokens: 1_000_000}
		cr := Cost(r)
		in := standardRates[model].Input
		if c5 == nil || c1 == nil || cr == nil {
			t.Fatalf("%s: cache rates missing", model)
		}
		// Compared with a tolerance: 3 * 0.1 does not round the same way as
		// 1e6 * 3 * 0.1 / 1e6, and that is float arithmetic rather than a price.
		if !near(*c5, in*cacheWrite5mMult) || !near(*c1, in*cacheWrite1hMult) ||
			!near(*cr, in*cacheReadMult) {
			t.Fatalf("%s: cache rates break the 1.25x/2x/0.1x ratio", model)
		}
	}
}
