package usage

// Deduplication key and ordering.
//
// One API response is written to the transcript many times as it streams, and a
// forked session copies its parent's history wholesale. Counting the raw lines
// inflates input tokens by 2.5x -- and not by a constant factor, so it reorders
// the project ranking, which is the one thing this feature is for.

// dedupeKey identifies one API response.
//
// RequestID alone is not enough: 55.6% of records in the default source have none
// (they come from other vendors' CLIs writing into the same transcript).
// MessageID alone is not enough either, since a streamed response repeats it.
// Together they are exact on every corpus measured.
type dedupeKey struct {
	messageID string
	requestID string
}

// order is the total order that decides which duplicate wins.
//
// It has to be a TOTAL order, not just a timestamp: 14 keys in one real profile
// appear in two files with identical timestamps and DIFFERENT working
// directories, so without the file and line tiebreak the project a record lands
// in depends on directory iteration order. Files are walked lexically so this is
// reproducible, and the jq oracle uses the same order.
type order struct {
	timestamp int64
	file      string
	line      int
}

func (o order) before(other order) bool {
	switch {
	case o.timestamp != other.timestamp:
		return o.timestamp < other.timestamp
	case o.file != other.file:
		return o.file < other.file
	default:
		return o.line < other.line
	}
}

// deduper keeps the last record for each key.
//
// Last, not per-field maximum. They look equivalent -- output only ever grows --
// but one key in a real corpus has a cache_read that SHRINKS in its final write,
// and a per-field max would splice two writes into a record that never existed.
//
// The winning record cannot be known before the scan ends, so the map holds
// records rather than just keys. That is inherent to global deduplication, and it
// is affordable: the largest corpus measured is 87k records.
type deduper struct {
	won map[dedupeKey]wonRecord
}

type wonRecord struct {
	rec Record
	ord order
}

func newDeduper() *deduper { return &deduper{won: map[dedupeKey]wonRecord{}} }

// offer keeps the record if it supersedes what is held for its key.
func (d *deduper) offer(r Record, o order) {
	k := dedupeKey{messageID: r.MessageID, requestID: r.RequestID}
	if prev, ok := d.won[k]; ok && !prev.ord.before(o) {
		return
	}
	d.won[k] = wonRecord{rec: r, ord: o}
}

// records returns the surviving records. Order is unspecified; every consumer
// aggregates rather than reads them in sequence.
func (d *deduper) records() []Record {
	out := make([]Record, 0, len(d.won))
	for _, w := range d.won {
		out = append(out, w.rec)
	}
	return out
}
