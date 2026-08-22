package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tuntran/agentcodeswitch/internal/usage"
)

// The text rendering of `acs usage`. Split from usage.go only because every Go
// file here stays under 200 non-blank lines.

func printUsage(r usage.Report, top int) {
	fmt.Printf("%s  %s\n", r.Source, windowLabel(r.Window))
	if r.Summary.Requests == 0 {
		fmt.Println("  no usage recorded yet")
		return
	}

	s := r.Summary
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	_, _ = fmt.Fprintf(tw, "  billable\t%s\t%s\t\n", num(s.Billable()), costLabel(r.Cost))
	_, _ = fmt.Fprintf(tw, "  input\t%s\t\t\n", num(s.InputTokens))
	_, _ = fmt.Fprintf(tw, "  output\t%s\t\t\n", num(s.OutputTokens))
	_, _ = fmt.Fprintf(tw, "  cache write\t%s\t\t\n", num(s.CacheWrite))
	// Cache reads sit outside the total on purpose: they run an order of magnitude
	// above every other count and folding them in would swamp the figure.
	_, _ = fmt.Fprintf(tw, "  cache read\t%s\t(outside the total)\t\n", num(s.CacheRead))
	_, _ = fmt.Fprintf(tw, "  requests\t%s\t\t\n", num(s.Requests))
	_ = tw.Flush()

	if s.UnpricedRequest > 0 {
		fmt.Printf("\n  %s requests (%s tokens) ran on models with no price table: %s\n",
			num(s.UnpricedRequest), num(s.UnpricedTokens), strings.Join(r.UnpricedModels, ", "))
		fmt.Println("  their tokens are counted; their cost is not guessed")
	}

	printProjects(r, top)
	printNotes(r)
}

func printProjects(r usage.Report, top int) {
	if len(r.ByProject) == 0 {
		return
	}
	fmt.Println("\n  BY PROJECT")
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  PROJECT\tREQ\tTOKENS\tCOST\t")
	for i, p := range r.ByProject {
		if i >= top {
			break
		}
		name := p.Project
		// The fold count travels with the row so a merged project can never be
		// mistaken for a single directory.
		if p.FoldedFrom > 1 {
			name += " (+" + strconv.Itoa(p.FoldedFrom-1) + ")"
		}
		_, _ = fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t\n",
			name, num(p.Requests), num(p.Billable()), costLabel(p.Cost))
	}
	_ = tw.Flush()
	if len(r.ByProject) > top {
		fmt.Printf("  showing %d of %d -- use --top %d\n", top, len(r.ByProject), len(r.ByProject))
	}
}

func printNotes(r usage.Report) {
	if r.SkippedLines > 0 {
		fmt.Printf("\n  %s lines could not be parsed and were skipped\n", num(r.SkippedLines))
	}
	// Zero everywhere measured so far. Reported so it cannot start happening
	// unnoticed: advisor work belongs to a different model than the parent's.
	if r.AdvisorIterations > 0 {
		fmt.Printf("  %s records carry advisor iterations, which acs does not attribute yet\n",
			num(r.AdvisorIterations))
	}
}

// costLabel renders money, or an em dash when acs refused to guess.
//
// This is the single most important line in this file. Turning "not priced" into
// "$0.00" would report free usage that was not free -- the same lie
// internal/quota's nil windows exist to prevent.
func costLabel(c *float64) string {
	if c == nil {
		return "—"
	}
	return fmt.Sprintf("$%.2f", *c)
}

func windowLabel(w usage.Window) string {
	switch {
	case w.Since == "" && w.Until == "":
		return "(all time)"
	case w.Since == "":
		return "(through " + w.Until + ")"
	case w.Until == "":
		return "(from " + w.Since + ")"
	default:
		return "(" + w.Since + " to " + w.Until + ")"
	}
}

// num groups thousands so a nine-digit token count stays readable.
func num(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
