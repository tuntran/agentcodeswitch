package usage

import (
	"os"
	"path/filepath"
	"testing"
)

// line builds one transcript record. Only the fields this package reads are set.
func line(id, reqID, ts, model, cwd string, in, out, cacheRead int) string {
	return `{"type":"assistant","timestamp":"` + ts + `","requestId":"` + reqID +
		`","cwd":"` + cwd + `","message":{"id":"` + id + `","model":"` + model +
		`","usage":{"input_tokens":` + itoa(in) + `,"output_tokens":` + itoa(out) +
		`,"cache_read_input_tokens":` + itoa(cacheRead) +
		`,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}}}}`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

// srcWith writes transcripts into a temporary source. Keys are file names.
func srcWith(t *testing.T, files map[string][]string) Source {
	t.Helper()
	root := t.TempDir()
	for name, lines := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		body := ""
		for _, l := range lines {
			body += l + "\n"
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Source{Name: "t", Root: root, Exists: true}
}

func scan(t *testing.T, s Source, opts Options) Report {
	t.Helper()
	r, err := Scan(s, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Counting raw lines inflates input tokens 2.5x on a real corpus, and not by a
// constant factor, so it reorders the project ranking this feature produces.
func TestKeepsLastWriteOfAStreamedResponse(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 10, 1, 0),
		line("m1", "r1", "2026-08-01T10:00:01Z", "claude-opus-5", "/p", 10, 50, 0),
		line("m1", "r1", "2026-08-01T10:00:02Z", "claude-opus-5", "/p", 10, 900, 0),
	}})
	got := scan(t, s, Options{})
	if got.RecordsKept != 1 {
		t.Fatalf("kept %d records, want 1", got.RecordsKept)
	}
	if got.Summary.OutputTokens != 900 {
		t.Fatalf("output = %d, want 900 (the last write, not the sum)",
			got.Summary.OutputTokens)
	}
}

// keep-last and per-field keep-max look equivalent because output only grows --
// but a real corpus has a key whose cache_read SHRINKS in its final write, and a
// per-field max would splice two writes into a record that never existed.
func TestKeepLastNotPerFieldMax(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 5, 10, 9000),
		line("m1", "r1", "2026-08-01T10:00:01Z", "claude-opus-5", "/p", 5, 99, 100),
	}})
	got := scan(t, s, Options{})
	if got.Summary.CacheRead != 100 {
		t.Fatalf("cache read = %d, want 100 (last), not 9000 (max)", got.Summary.CacheRead)
	}
	if got.Summary.OutputTokens != 99 {
		t.Fatalf("output = %d, want 99", got.Summary.OutputTokens)
	}
}

// A forked session copies its parent's history, so the same response appears in
// two files. 55 keys in one real profile do this.
func TestDeduplicatesAcrossFiles(t *testing.T) {
	l := line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 10, 20, 0)
	s := srcWith(t, map[string][]string{"a.jsonl": {l}, "b.jsonl": {l}})
	got := scan(t, s, Options{})
	if got.RecordsKept != 1 {
		t.Fatalf("kept %d, want 1 -- cross-file duplicates must collapse", got.RecordsKept)
	}
	if got.Summary.OutputTokens != 20 {
		t.Fatalf("output = %d, want 20", got.Summary.OutputTokens)
	}
}

// 14 keys in one real profile appear in two files with identical timestamps and
// different working directories. Without a total order the project they land in
// depends on directory iteration order.
func TestTieBreakIsDeterministic(t *testing.T) {
	ts := "2026-08-01T10:00:00Z"
	s := srcWith(t, map[string][]string{
		"a.jsonl": {line("m1", "r1", ts, "claude-opus-5", "/alpha", 1, 1, 0)},
		"z.jsonl": {line("m1", "r1", ts, "claude-opus-5", "/zulu", 1, 1, 0)},
	})
	first := scan(t, s, Options{Raw: true})
	for i := 0; i < 5; i++ {
		again := scan(t, s, Options{Raw: true})
		if again.ByProject[0].Project != first.ByProject[0].Project {
			t.Fatalf("project flipped between runs: %q then %q",
				first.ByProject[0].Project, again.ByProject[0].Project)
		}
	}
	// z.jsonl sorts last, so its record is the one kept.
	if first.ByProject[0].Project != "/zulu" {
		t.Fatalf("kept %q, want /zulu (last in lexical file order)",
			first.ByProject[0].Project)
	}
}

// iterations are a breakdown of the parent, not extra work.
func TestIterationsAreNotAdded(t *testing.T) {
	l := `{"type":"assistant","timestamp":"2026-08-01T10:00:00Z","requestId":"r1",` +
		`"cwd":"/p","message":{"id":"m1","model":"claude-opus-5","usage":{` +
		`"input_tokens":2,"output_tokens":181,"cache_read_input_tokens":0,` +
		`"iterations":[{"type":"message","input_tokens":2,"output_tokens":181}]}}}`
	got := scan(t, srcWith(t, map[string][]string{"a.jsonl": {l}}), Options{})
	if got.Summary.OutputTokens != 181 {
		t.Fatalf("output = %d, want 181 -- iterations must not be added", got.Summary.OutputTokens)
	}
}

// On a refusal fallback the parent counts only the model that served, and
// message.model names it. Reading the model from the first iteration would bill
// the work to the model that refused.
func TestFallbackUsesParentModel(t *testing.T) {
	l := `{"type":"assistant","timestamp":"2026-08-01T10:00:00Z","requestId":"r1",` +
		`"cwd":"/p","message":{"id":"m1","model":"claude-opus-4-8","usage":{` +
		`"input_tokens":2,"output_tokens":245,"cache_read_input_tokens":0,"iterations":[` +
		`{"type":"message","model":"claude-fable-5","input_tokens":2,"output_tokens":3},` +
		`{"type":"fallback_message","model":"claude-opus-4-8","input_tokens":2,"output_tokens":245}]}}}`
	got := scan(t, srcWith(t, map[string][]string{"a.jsonl": {l}}), Options{})
	if got.RecordsKept != 1 || len(got.ByModel) != 1 {
		t.Fatalf("want one record on one model, got %d/%d", got.RecordsKept, len(got.ByModel))
	}
	if got.ByModel[0].Model != "claude-opus-4-8" {
		t.Fatalf("model = %q, want claude-opus-4-8", got.ByModel[0].Model)
	}
	if got.Summary.OutputTokens != 245 {
		t.Fatalf("output = %d, want 245", got.Summary.OutputTokens)
	}
}

func TestSidechainIsCounted(t *testing.T) {
	main := line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 10, 10, 0)
	side := `{"type":"assistant","isSidechain":true,"timestamp":"2026-08-01T10:00:01Z",` +
		`"requestId":"r2","cwd":"/p","message":{"id":"m2","model":"claude-opus-5",` +
		`"usage":{"input_tokens":5,"output_tokens":5,"cache_read_input_tokens":0}}}`
	got := scan(t, srcWith(t, map[string][]string{"a.jsonl": {main, side}}), Options{})
	if got.Summary.OutputTokens != 15 {
		t.Fatalf("output = %d, want 15 -- a subagent's call bills separately",
			got.Summary.OutputTokens)
	}
}

func TestWindowFiltersInclusively(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 1, 1, 0),
		line("m2", "r2", "2026-08-05T10:00:00Z", "claude-opus-5", "/p", 1, 1, 0),
		line("m3", "r3", "2026-08-09T10:00:00Z", "claude-opus-5", "/p", 1, 1, 0),
	}})
	got := scan(t, s, Options{Window: Window{Since: "2026-08-01", Until: "2026-08-05"}})
	if got.Summary.Requests != 2 {
		t.Fatalf("requests = %d, want 2 (both bounds inclusive)", got.Summary.Requests)
	}
}

// A bucket where nothing could be priced must report "not priced", not $0.00.
func TestFullyUnpricedBucketHasNilCost(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "gpt-5.6-sol", "/p", 100, 100, 0),
	}})
	got := scan(t, s, Options{})
	if got.Cost != nil {
		t.Fatalf("cost = %v, want nil for an entirely unpriced source", *got.Cost)
	}
	if got.Summary.Billable() != 200 {
		t.Fatalf("billable = %d, want 200 -- tokens still count", got.Summary.Billable())
	}
	if len(got.UnpricedModels) != 1 || got.UnpricedModels[0] != "gpt-5.6-sol" {
		t.Fatalf("unpriced models = %v", got.UnpricedModels)
	}
}

// A mixed bucket keeps the real subtotal of what could be priced.
func TestPartlyPricedBucketKeepsSubtotal(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		line("m1", "r1", "2026-08-01T10:00:00Z", "gpt-5.6-sol", "/p", 100, 100, 0),
		line("m2", "r2", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 1000000, 0, 0),
	}})
	got := scan(t, s, Options{})
	if got.Cost == nil {
		t.Fatal("a partly priced bucket must keep its subtotal, not go nil")
	}
	if *got.Cost != 5.0 {
		t.Fatalf("cost = %v, want 5", *got.Cost)
	}
	if got.Summary.UnpricedRequest != 1 {
		t.Fatalf("unpriced requests = %d, want 1", got.Summary.UnpricedRequest)
	}
}

func TestMissingSourceIsEmptyNotAnError(t *testing.T) {
	got := scan(t, Source{Name: "new", Root: "/nope", Exists: false}, Options{})
	if got.Summary.Requests != 0 || len(got.ByProject) != 0 {
		t.Fatal("a profile with no transcripts yet should report empty")
	}
}

func TestCorruptLineIsSkippedNotFatal(t *testing.T) {
	s := srcWith(t, map[string][]string{"a.jsonl": {
		`{"type":"assistant" BROKEN`,
		line("m1", "r1", "2026-08-01T10:00:00Z", "claude-opus-5", "/p", 7, 7, 0),
	}})
	got := scan(t, s, Options{})
	if got.SkippedLines != 1 {
		t.Fatalf("skipped = %d, want 1", got.SkippedLines)
	}
	if got.Summary.OutputTokens != 7 {
		t.Fatalf("the good line must still count, got %d", got.Summary.OutputTokens)
	}
}
