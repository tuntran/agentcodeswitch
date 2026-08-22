package usage

import "strings"

// Folding turns a working directory into the project it belongs to.
//
// The rule is pure string processing and never touches the filesystem. Half the
// cwd values in a real corpus point at directories that no longer exist -- deleted
// worktrees, deleted projects -- so any rule that stats a path silently loses
// exactly the history this feature exists to show.
//
// Measured on one real profile: 111 distinct cwd values, 22 real projects. The cwd
// also changes mid-session in 42.5% of sessions, so leaving it unfolded scatters
// one project across a dozen rows.

// worktreeMarkers are the path segments that separate a project from a checkout
// of it. Everything from the marker onwards is dropped.
var worktreeMarkers = []string{"/.claude/worktrees/", "/worktrees/"}

// scaffoldDirs are directories that belong to a project rather than being one.
// A cwd inside them folds back up to the project.
var scaffoldDirs = map[string]bool{
	"plans": true, "docs": true, "apps": true, "packages": true,
	"src": true, "e2e": true, "test": true, "tests": true,
	"scripts": true, "internal": true, "cmd": true,
}

// workspaceChildren is how many distinct children make a directory a workspace
// rather than a project.
//
// Without this cutoff every path folds all the way up to $HOME, because $HOME is
// itself a cwd in most corpora. Four is low enough to catch ~/Developer/indie and
// high enough to leave a monorepo with three packages alone.
const workspaceChildren = 4

// Folder folds cwd values to projects for one source. Build it once per scan with
// the full set of observed cwd values.
type Folder struct {
	observed   map[string]bool
	workspaces map[string]bool
	raw        bool
}

// NewFolder prepares folding for a set of observed working directories. When raw
// is true every cwd stays its own project.
func NewFolder(observed []string, raw bool) *Folder {
	f := &Folder{observed: map[string]bool{}, workspaces: map[string]bool{}, raw: raw}
	for _, c := range observed {
		f.observed[c] = true
	}
	kids := map[string]map[string]bool{}
	for _, c := range observed {
		parts := strings.Split(c, "/")
		for n := 3; n < len(parts); n++ {
			anc := strings.Join(parts[:n], "/")
			if kids[anc] == nil {
				kids[anc] = map[string]bool{}
			}
			kids[anc][parts[n]] = true
		}
	}
	for anc, set := range kids {
		if len(set) >= workspaceChildren {
			f.workspaces[anc] = true
		}
	}
	return f
}

// Fold returns the project a working directory belongs to.
func (f *Folder) Fold(cwd string) string {
	if f.raw || cwd == NoCWD {
		return cwd
	}
	p := cwd
	for _, marker := range worktreeMarkers {
		if i := strings.Index(p, marker); i >= 0 {
			p = p[:i]
		}
	}
	p = trimScaffold(p)
	// Deepest observed ancestor wins. Shallowest would swallow every project into
	// whichever high directory happens to have been a cwd once.
	parts := strings.Split(p, "/")
	for n := len(parts) - 1; n > 3; n-- {
		anc := strings.Join(parts[:n], "/")
		if anc != p && f.observed[anc] && !f.workspaces[anc] {
			return anc
		}
	}
	return p
}

// trimScaffold drops the shallowest scaffold segment and everything under it.
//
// The floor keeps at least one path segment, so a scaffold name cannot erase the
// whole path. It walks from the deepest segment up, which handles a path that
// nests two of them (apps/ inside a worktree, plans/ inside apps/).
func trimScaffold(p string) string {
	parts := strings.Split(p, "/")
	for n := len(parts) - 1; n >= 2; n-- {
		if scaffoldDirs[parts[n]] {
			parts = parts[:n]
		}
	}
	return strings.Join(parts, "/")
}
