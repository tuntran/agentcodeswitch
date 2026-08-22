package usage

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// entry mirrors the fields of one JSONL line that this package reads.
//
// Everything else in the line is ignored. Unknown fields are normal: the format
// belongs to Claude Code and gains fields without notice.
type entry struct {
	Type      string  `json:"type"`
	Timestamp string  `json:"timestamp"`
	RequestID string  `json:"requestId"`
	CWD       string  `json:"cwd"`
	Message   message `json:"message"`
}

type message struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	Usage *usage `json:"usage"`
}

type usage struct {
	InputTokens              int             `json:"input_tokens"`
	OutputTokens             int             `json:"output_tokens"`
	CacheCreationInputTokens int             `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int             `json:"cache_read_input_tokens"`
	CacheCreation            map[string]int  `json:"cache_creation"`
	Speed                    string          `json:"speed"`
	ServiceTier              string          `json:"service_tier"`
	InferenceGeo             string          `json:"inference_geo"`
	ServerToolUse            *serverToolUse  `json:"server_tool_use"`
	Iterations               []iterationSpec `json:"iterations"`
}

type serverToolUse struct {
	WebSearchRequests int `json:"web_search_requests"`
}

// iterationSpec is read only to detect advisor_message. The token counts inside
// iterations are NEVER added: they are a breakdown of the parent, and on 4309 of
// 4318 records they sum to exactly the parent's own figures. The nine that differ
// all carry a fallback_message, where the parent correctly counts only the model
// that actually served -- which message.model also names.
type iterationSpec struct {
	Type string `json:"type"`
}

const advisorIteration = "advisor_message"

var (
	contextSuffix = regexp.MustCompile(`\[[^\]]*\]$`)
	dateSuffix    = regexp.MustCompile(`-\d{8}$`)
)

// NormalizeModel folds a model string to its canonical name.
//
// Snapshot suffixes price identically, so folding them here keeps one series per
// model everywhere downstream. The vendor prefix matters too: a real transcript
// carries "anthropic/claude-sonnet-4-5-20250929", and a prefix-blind lookup would
// report a priced model as unpriced.
func NormalizeModel(m string) string {
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	m = contextSuffix.ReplaceAllString(m, "")
	return dateSuffix.ReplaceAllString(m, "")
}

// parseLine turns one JSONL line into a Record.
//
// ok is false for every line this package does not measure, which is most of
// them. An unparseable line is skipped rather than fatal: one corrupt line must
// not lose a whole source.
func parseLine(line []byte) (Record, bool) {
	var e entry
	if err := json.Unmarshal(line, &e); err != nil {
		return Record{}, false
	}
	if e.Type != "assistant" || e.Message.Usage == nil || e.Timestamp == "" {
		return Record{}, false
	}
	u := e.Message.Usage

	ts, err := time.Parse(time.RFC3339, e.Timestamp)
	if err != nil {
		return Record{}, false
	}

	write5m, write1h, unpriceable := cacheWrites(u)

	raw := e.Message.Model
	if raw == "" {
		raw = "unknown"
	}
	rec := Record{
		MessageID:       e.Message.ID,
		RequestID:       e.RequestID,
		Timestamp:       ts,
		Date:            ts.UTC().Format(time.DateOnly),
		Model:           NormalizeModel(raw),
		RawModel:        raw,
		CWD:             e.CWD,
		InputTokens:     u.InputTokens,
		OutputTokens:    u.OutputTokens,
		CacheWrite5m:    write5m,
		CacheWrite1h:    write1h,
		CacheReadTokens: u.CacheReadInputTokens,
		Speed:           u.Speed,
		ServiceTier:     u.ServiceTier,
		InferenceGeo:    u.InferenceGeo,
		Unpriceable:     unpriceable,
	}
	if u.ServerToolUse != nil {
		rec.WebSearches = u.ServerToolUse.WebSearchRequests
	}
	if rec.CWD == "" {
		rec.CWD = NoCWD
	}
	if rec.MessageID == "" {
		// Without an id there is no way to recognise a retransmission, so the line
		// gets a key that cannot collide instead of sharing the empty one.
		rec.MessageID = "noid:" + e.Timestamp
	}
	return rec, true
}

// NoCWD is the bucket for records that carry no working directory. It is visible
// on purpose: silently dropping them would understate a real project.
const NoCWD = "(no cwd)"

// cacheWrites splits cache creation into the two billed tiers.
//
// The total is derived from the split rather than read from
// cache_creation_input_tokens: on a handful of entries the top-level figure
// under-reports the split, and deriving keeps the counters and the cost that bills
// them from ever disagreeing.
//
// A tier this package does not model would bill as zero -- the exact silent
// under-billing this whole package exists to prevent -- so it refuses to price the
// record instead.
func cacheWrites(u *usage) (write5m, write1h int, unpriceable bool) {
	if len(u.CacheCreation) == 0 {
		// Older transcripts carry only the total, with no 5m/1h split.
		return u.CacheCreationInputTokens, 0, false
	}
	write5m = u.CacheCreation["ephemeral_5m_input_tokens"]
	write1h = u.CacheCreation["ephemeral_1h_input_tokens"]
	declared := 0
	for _, v := range u.CacheCreation {
		declared += v
	}
	return write5m, write1h, declared != write5m+write1h
}

// hasAdvisorIteration reports an iteration kind that would need its own model
// attribution. There are none in any transcript measured so far, but staying
// silent is how the advisor's usage would go missing once there are.
func hasAdvisorIteration(u *usage) bool {
	for _, it := range u.Iterations {
		if it.Type == advisorIteration {
			return true
		}
	}
	return false
}
