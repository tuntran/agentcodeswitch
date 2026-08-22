package usage

import (
	"os"
	"path/filepath"

	"github.com/tuntran/agentcodeswitch/internal/profile"
)

// DefaultSource is the name of the ~/.claude source.
//
// It is not an acs profile, and `acs add default` would otherwise be legal and
// produce two different things with the same name. internal/profile reserves it.
const DefaultSource = "default"

// Source is one place transcripts live.
type Source struct {
	Name string
	// Root is <config dir>/projects.
	Root string
	// Foreign marks a root acs does not own. ~/.claude belongs to Claude Code; acs
	// reads it and must never write there.
	Foreign bool
	// Exists reports whether Root is present. A source with no transcripts is still
	// listed: disappearing quietly is how a source gets forgotten.
	Exists bool
}

// Sources lists every source: one per acs profile, plus the default config dir.
//
// A broken profile entry is returned as an error alongside the sources that are
// fine, matching profile.List.
func Sources() ([]Source, error) {
	profiles, err := profile.List()
	out := make([]Source, 0, len(profiles)+1)
	for _, p := range profiles {
		out = append(out, newSource(p.Name, filepath.Join(p.Dir, "projects"), false))
	}
	out = append(out, newSource(DefaultSource,
		filepath.Join(profile.DefaultConfigDir(), "projects"), true))
	return out, err
}

func newSource(name, root string, foreign bool) Source {
	info, statErr := os.Stat(root)
	return Source{
		Name:    name,
		Root:    root,
		Foreign: foreign,
		Exists:  statErr == nil && info.IsDir(),
	}
}

// FindSource returns one source by name.
func FindSource(name string) (Source, bool, error) {
	all, err := Sources()
	for _, s := range all {
		if s.Name == name {
			return s, true, err
		}
	}
	return Source{}, false, err
}

// SourceNames is the list of valid names, for error messages.
func SourceNames(all []Source) []string {
	names := make([]string, 0, len(all))
	for _, s := range all {
		names = append(names, s.Name)
	}
	return names
}
