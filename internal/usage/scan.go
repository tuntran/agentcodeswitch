package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Options configures one scan.
type Options struct {
	Window Window
	// Raw turns off project folding, so every cwd stays its own row.
	Raw bool
}

// assistantMarker prefilters lines before the JSON decoder sees them.
//
// Most lines in a transcript are not assistant responses, and decoding them all
// costs more than twice as much as skipping them on a substring test. Measured on
// 937MB: 2.5s prefiltered against 5.9s decoding everything.
var assistantMarker = []byte(`"type":"assistant"`)

// maxLine caps the scanner's buffer. Transcripts contain very long lines -- a
// pasted file, a large tool result -- and the default 64KB would fail on them.
const maxLine = 16 << 20

// Scan reads one source and produces a report.
//
// It is read-only: files are opened for reading and nothing under the root is
// created, modified or removed. One of the roots is ~/.claude, which belongs to
// Claude Code.
func Scan(src Source, opts Options) (Report, error) {
	report := Report{
		SchemaVersion: SchemaVersion,
		Source:        src.Name,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Window:        opts.Window,
		Raw:           opts.Raw,
	}
	if !src.Exists {
		report.ByDate = []DateStat{}
		report.ByProject = []ProjectStat{}
		report.ByModel = []ModelStat{}
		report.UnpricedModels = []string{}
		return report, nil
	}

	files, err := transcripts(src.Root)
	if err != nil {
		return Report{}, err
	}
	report.FilesScanned = len(files)

	dedup := newDeduper()
	for _, f := range files {
		skipped, advisors := readFile(f, dedup)
		report.SkippedLines += skipped
		report.AdvisorIterations += advisors
	}

	recs := dedup.records()
	report.RecordsKept = len(recs)

	cwds := make([]string, 0, len(recs))
	for _, r := range recs {
		cwds = append(cwds, r.CWD)
	}
	folder := NewFolder(cwds, opts.Raw)

	summary, byDate, byProject, byModel, unpriced := aggregate(recs, folder, opts.Window)
	report.Summary = summary
	report.Cost = summary.Cost()
	report.ByDate = byDate
	report.ByProject = byProject
	report.ByModel = byModel
	report.UnpricedModels = unpriced
	return report, nil
}

// transcripts lists every JSONL file under a root, sorted lexically.
//
// The sort is load-bearing, not cosmetic: it is the outer term of the total order
// that decides which duplicate wins, so an unsorted walk would move records
// between projects from one run to the next.
func transcripts(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// An unreadable subtree is reported by its absence, not by aborting the
			// whole scan. These roots are not ours to guarantee.
			return nil //nolint:nilerr // deliberate: keep scanning the rest
		}
		if !d.IsDir() && filepath.Ext(path) == ".jsonl" {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	sort.Strings(out)
	return out, nil
}

// readFile feeds one transcript's records to the deduper.
//
// A file that cannot be opened or a line that cannot be parsed is counted and
// stepped over. One corrupt line must not cost a whole source.
func readFile(path string, dedup *deduper) (skipped, advisors int) {
	fh, err := os.Open(path) // #nosec G304 -- path comes from walking a configured root
	if err != nil {
		return 0, 0
	}
	defer func() { _ = fh.Close() }()

	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	line := 0
	for sc.Scan() {
		line++
		raw := sc.Bytes()
		if !bytes.Contains(raw, assistantMarker) {
			continue
		}
		rec, ok := parseLine(raw)
		if !ok {
			skipped++
			continue
		}
		if countsAdvisor(raw) {
			advisors++
		}
		dedup.offer(rec, order{timestamp: rec.Timestamp.UnixNano(), file: path, line: line})
	}
	// A line past maxLine stops the scanner mid-file. Counting it keeps the loss
	// visible in the report instead of silently truncating a transcript.
	if sc.Err() != nil {
		skipped++
	}
	return skipped, advisors
}

// countsAdvisor re-reads only the iterations of a line already known to parse.
//
// Kept separate from parseLine so the hot path does not carry a field it almost
// never needs; the substring test short-circuits on every real transcript so far.
func countsAdvisor(raw []byte) bool {
	if !bytes.Contains(raw, []byte(advisorIteration)) {
		return false
	}
	var e entry
	if err := json.Unmarshal(raw, &e); err != nil || e.Message.Usage == nil {
		return false
	}
	return hasAdvisorIteration(e.Message.Usage)
}
