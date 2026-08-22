package usage

import "testing"

func TestFoldWorktreesAndScaffoldIntoProject(t *testing.T) {
	observed := []string{
		"/Users/x/dev/indie/synkao-crm",
		"/Users/x/dev/indie/synkao-crm/synkao",
		"/Users/x/dev/indie/synkao-crm/worktrees/mail-reply",
		"/Users/x/dev/indie/synkao-crm/worktrees/mail-reply/apps/api",
		"/Users/x/dev/indie/synkao-crm/plans/some-plan",
		"/Users/x/dev/indie/scraper-ads",
		"/Users/x/dev/indie/scraper-ads/api/src",
	}
	f := NewFolder(observed, false)
	crm := "/Users/x/dev/indie/synkao-crm"
	for _, in := range observed[:5] {
		if got := f.Fold(in); got != crm {
			t.Errorf("Fold(%q) = %q, want %q", in, got, crm)
		}
	}
	ads := "/Users/x/dev/indie/scraper-ads"
	if got := f.Fold(observed[6]); got != ads {
		t.Errorf("Fold(%q) = %q, want %q", observed[6], got, ads)
	}
}

// Without the workspace cutoff every path rolls all the way up to $HOME, because
// $HOME is itself a working directory in most corpora. This happened while
// prototyping and collapsed 111 projects into 1.
func TestWorkspaceDirDoesNotSwallowItsProjects(t *testing.T) {
	observed := []string{
		"/Users/x",
		"/Users/x/dev",
		"/Users/x/dev/alpha",
		"/Users/x/dev/beta",
		"/Users/x/dev/gamma",
		"/Users/x/dev/delta",
		"/Users/x/dev/alpha/apps/web",
	}
	f := NewFolder(observed, false)
	if got := f.Fold("/Users/x/dev/alpha/apps/web"); got != "/Users/x/dev/alpha" {
		t.Fatalf("got %q, want /Users/x/dev/alpha", got)
	}
	if got := f.Fold("/Users/x/dev/beta"); got != "/Users/x/dev/beta" {
		t.Fatalf("beta folded to %q -- a workspace must not absorb its projects", got)
	}
}

func TestRawDisablesFolding(t *testing.T) {
	observed := []string{"/p", "/p/worktrees/w", "/p/apps/api"}
	f := NewFolder(observed, true)
	for _, in := range observed {
		if got := f.Fold(in); got != in {
			t.Errorf("raw Fold(%q) = %q, want it unchanged", in, got)
		}
	}
}

func TestNoCWDStaysItsOwnBucket(t *testing.T) {
	f := NewFolder([]string{NoCWD, "/p"}, false)
	if got := f.Fold(NoCWD); got != NoCWD {
		t.Fatalf("got %q, want %q -- records with no cwd must stay visible", got, NoCWD)
	}
}

func TestFoldedFromIsReported(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 1, 1, 0),
		line("m2", "r2", "2026-08-01T10:00:01Z", "claude-opus-5", "/p/worktrees/w", 1, 1, 0),
		line("m3", "r3", "2026-08-01T10:00:02Z", "claude-opus-5", "/p/apps/api", 1, 1, 0),
	}})
	got := scan(t, s, Options{})
	if len(got.ByProject) != 1 {
		t.Fatalf("want one folded project, got %d", len(got.ByProject))
	}
	// The UI shows this as a chip so folding is never silent.
	if got.ByProject[0].FoldedFrom != 3 {
		t.Fatalf("foldedFrom = %d, want 3", got.ByProject[0].FoldedFrom)
	}

	raw := scan(t, s, Options{Raw: true})
	if len(raw.ByProject) != 3 {
		t.Fatalf("--raw should show 3 rows, got %d", len(raw.ByProject))
	}
}

func TestNormalizeModel(t *testing.T) {
	cases := map[string]string{
		"claude-haiku-4-5-20251001":            "claude-haiku-4-5",
		"claude-opus-4-8[1m]":                  "claude-opus-4-8",
		"anthropic/claude-sonnet-4-5-20250929": "claude-sonnet-4-5",
		"claude-opus-5":                        "claude-opus-5",
		"gpt-5.4-mini-2026-03-17":              "gpt-5.4-mini-2026-03-17",
	}
	for in, want := range cases {
		if got := NormalizeModel(in); got != want {
			t.Errorf("NormalizeModel(%q) = %q, want %q", in, got, want)
		}
	}
}
