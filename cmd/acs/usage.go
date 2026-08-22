package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/tuntran/agentcodeswitch/internal/config"
	"github.com/tuntran/agentcodeswitch/internal/usage"
)

// cmdUsage reports token consumption and API-equivalent cost for one source.
//
// Exit status is 0 even when a source has no transcripts: a profile that has not
// run Claude Code yet is information, not a failure. Only an unreadable config or
// an unknown source name exits 1.
func cmdUsage(args []string) error {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	since := fs.String("since", "", "earliest UTC date, YYYY-MM-DD (inclusive)")
	until := fs.String("until", "", "latest UTC date, YYYY-MM-DD (inclusive)")
	top := fs.Int("top", 15, "how many projects to print")
	raw := fs.Bool("raw", false, "do not fold worktrees and subdirectories into the parent project")
	all := fs.Bool("all", false, "report every source in turn")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if err := validDate(*since); err != nil {
		return err
	}
	if err := validDate(*until); err != nil {
		return err
	}

	// Checked separately from Sources so a broken config exits 1 while a single
	// broken profile does not.
	if _, err := config.Load(); err != nil {
		return exitError{code: 1, err: err}
	}
	sources, listErr := usage.Sources()
	if listErr != nil {
		fmt.Fprintln(os.Stderr, "acs: "+listErr.Error())
	}

	targets, err := pickSources(fs.Args(), sources, *all)
	if err != nil {
		return err
	}

	opts := usage.Options{Window: usage.Window{Since: *since, Until: *until}, Raw: *raw}
	reports := make([]usage.Report, 0, len(targets))
	for _, s := range targets {
		r, scanErr := usage.Scan(s, opts)
		if scanErr != nil {
			fmt.Fprintln(os.Stderr, "acs: "+scanErr.Error())
			continue
		}
		reports = append(reports, r)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		// The shape keys on the flag, never on how many reports came back. Keying
		// on the count makes `--all` return an object on a machine with one source
		// -- or when a scan error drops all but one -- so `jq '.[]'` breaks for
		// reasons that have nothing to do with the command the caller typed.
		if *all {
			return enc.Encode(reports)
		}
		// No report without --all means no source was picked or its scan failed,
		// both already explained on stderr. `null` keeps stdout parseable.
		if len(reports) == 0 {
			return enc.Encode(nil)
		}
		return enc.Encode(reports[0])
	}
	for i, r := range reports {
		if i > 0 {
			fmt.Println()
		}
		printUsage(r, *top)
	}
	return nil
}

// pickSources resolves the positional argument to the sources to scan.
//
// With no argument and more than one source, it lists them and scans nothing:
// guessing which account someone meant is how a report gets misread. The list
// goes to stderr because stdout carries the report, and under --json that stream
// has to stay parseable.
func pickSources(args []string, all []usage.Source, everySource bool) ([]usage.Source, error) {
	switch {
	case everySource:
		return all, nil
	case len(args) > 1:
		return nil, fmt.Errorf("usage takes at most one source (got %d)", len(args))
	case len(args) == 1:
		for _, s := range all {
			if s.Name == args[0] {
				return []usage.Source{s}, nil
			}
		}
		return nil, exitError{code: 1, err: fmt.Errorf("unknown source %q -- available: %s",
			args[0], strings.Join(usage.SourceNames(all), " "))}
	case len(all) == 1:
		return all, nil
	default:
		fmt.Fprintln(os.Stderr, "pick a source: "+strings.Join(usage.SourceNames(all), " "))
		return nil, nil
	}
}

// validDate rejects a malformed bound early, so a typo cannot silently widen the
// window to everything.
func validDate(d string) error {
	if d == "" {
		return nil
	}
	if len(d) != 10 || d[4] != '-' || d[7] != '-' {
		return fmt.Errorf("date %q is not YYYY-MM-DD", d)
	}
	for i, c := range d {
		if i == 4 || i == 7 {
			continue
		}
		if c < '0' || c > '9' {
			return fmt.Errorf("date %q is not YYYY-MM-DD", d)
		}
	}
	return nil
}
