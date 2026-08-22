package main

import (
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/tuntran/agentcodeswitch/internal/profile"
	"github.com/tuntran/agentcodeswitch/internal/usage"
)

// Both names have to be reserved or the positional grammar breaks: `acs usage`
// would be ambiguous with a profile called usage, and `default` is the name the
// ~/.claude source answers to.
func TestUsageAndDefaultAreReserved(t *testing.T) {
	for _, name := range []string{"usage", "default"} {
		if !slices.Contains(profile.Reserved(), name) {
			t.Errorf("%q is not reserved", name)
		}
		if err := profile.ValidateName(name); err == nil {
			t.Errorf("ValidateName(%q) allowed a reserved name", name)
		}
	}
}

// parseFlags has a history of mishandling flags that follow a positional, and
// `acs usage per --json` is exactly that shape.
func TestUsageFlagsAfterSource(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantJSON  bool
		wantSince string
		wantArgs  []string
	}{
		{"flag after source", []string{"per", "--json"}, true, "", []string{"per"}},
		{"flag before source", []string{"--json", "per"}, true, "", []string{"per"}},
		{"value flag after source", []string{"per", "--since", "2026-08-01"}, false,
			"2026-08-01", []string{"per"}},
		{"no source", []string{"--json"}, true, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("usage", flag.ContinueOnError)
			asJSON := fs.Bool("json", false, "")
			since := fs.String("since", "", "")
			fs.Int("top", 15, "")
			fs.Bool("raw", false, "")
			fs.Bool("all", false, "")
			if err := parseFlags(fs, tt.args); err != nil {
				t.Fatal(err)
			}
			if *asJSON != tt.wantJSON {
				t.Errorf("json = %v, want %v", *asJSON, tt.wantJSON)
			}
			if *since != tt.wantSince {
				t.Errorf("since = %q, want %q", *since, tt.wantSince)
			}
			if !slices.Equal(fs.Args(), tt.wantArgs) {
				t.Errorf("positional = %v, want %v", fs.Args(), tt.wantArgs)
			}
		})
	}
}

func TestValidDate(t *testing.T) {
	for _, ok := range []string{"", "2026-08-01", "1999-12-31"} {
		if err := validDate(ok); err != nil {
			t.Errorf("validDate(%q) = %v, want nil", ok, err)
		}
	}
	// A typo must be rejected rather than silently widening the window.
	for _, bad := range []string{"2026-8-1", "26-08-01", "2026/08/01", "yesterday"} {
		if err := validDate(bad); err == nil {
			t.Errorf("validDate(%q) accepted a malformed date", bad)
		}
	}
}

func TestPickSources(t *testing.T) {
	all := []usage.Source{{Name: "per"}, {Name: "com"}, {Name: usage.DefaultSource}}

	got, err := pickSources([]string{"com"}, all, false)
	if err != nil || len(got) != 1 || got[0].Name != "com" {
		t.Fatalf("named source: got %v, err %v", got, err)
	}

	if got, err = pickSources(nil, all, true); err != nil || len(got) != 3 {
		t.Fatalf("--all should scan every source, got %d", len(got))
	}

	// An unknown name is an error that names the alternatives, not a silent
	// fallback to some other account's numbers.
	_, err = pickSources([]string{"nope"}, all, false)
	if err == nil || !strings.Contains(err.Error(), "per") {
		t.Fatalf("unknown source error should list the available ones, got %v", err)
	}

	// With several sources and no argument, guessing which account someone meant
	// is how a report gets misread.
	got, err = pickSources(nil, all, false)
	if err != nil || got != nil {
		t.Fatalf("ambiguous call should scan nothing, got %v err %v", got, err)
	}
}

// "not priced" must never render as free usage.
func TestCostLabelKeepsUnknownDistinctFromZero(t *testing.T) {
	if got := costLabel(nil); got != "—" {
		t.Fatalf("nil cost = %q, want an em dash", got)
	}
	zero := 0.0
	if got := costLabel(&zero); got != "$0.00" {
		t.Fatalf("real zero = %q, want $0.00", got)
	}
}

func TestNumGroupsThousands(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1,000", 17550: "17,550",
		92828070: "92,828,070"}
	for in, want := range cases {
		if got := num(in); got != want {
			t.Errorf("num(%d) = %q, want %q", in, got, want)
		}
	}
}
