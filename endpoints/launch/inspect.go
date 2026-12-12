package launch

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/configure"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/ox"
)

// Inspect takes a snapshot without the runlock. Launchers must revalidate
// the chosen entry under the lock before using it.
func Inspect(rc *butlerd.RequestContext, params butlerd.LaunchInspectParams) (*butlerd.LaunchInspectResult, error) {
	info, err := resolveCaveFolder(rc, params.CaveID)
	if err != nil {
		return nil, err
	}
	return inspectFolder(rc.Ctx, rc.Consumer, info.installFolder, params.DeepProbe)
}

func inspectFolder(ctx context.Context, consumer *state.Consumer, folder string, deepProbe bool) (*butlerd.LaunchInspectResult, error) {
	app, err := manifest.Read(folder)
	if err != nil {
		return nil, err
	}
	verdict, err := configure.Scan(ctx, folder, consumer, deepProbe)
	if err != nil {
		return nil, err
	}
	result := &butlerd.LaunchInspectResult{
		InstallFolder: folder,
		Candidates:    verdict.Candidates,
		Actions:       []butlerd.InspectedAction{},
	}
	if result.Candidates == nil {
		result.Candidates = []*dash.Candidate{}
	}
	for _, c := range result.Candidates {
		c.Path = filepath.ToSlash(filepath.Clean(c.Path))
	}
	if app == nil {
		return result, nil
	}

	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, action := range app.Actions {
		result.Actions = append(result.Actions, butlerd.InspectedAction{
			Action:  action,
			Matches: inspectAction(root, action, result.Candidates),
		})
	}
	return result, nil
}

func inspectAction(root *os.Root, action manifest.Action, candidates []*dash.Candidate) []butlerd.ActionMatch {
	matches := []butlerd.ActionMatch{}
	// Only an explicit "." may select the installation root.
	if action.Path == "" {
		return matches
	}
	seen := make(map[string]bool)
	for _, platform := range []ox.Platform{ox.PlatformLinux, ox.PlatformWindows, ox.PlatformOSX} {
		if !action.RunsOn(platform) {
			continue
		}
		path, err := filepath.Rel(root.Name(), action.ExpandPath(platform, root.Name()))
		if err != nil || !filepath.IsLocal(path) || seen[path] {
			continue
		}
		seen[path] = true
		info, err := root.Stat(path)
		if err != nil {
			// URLs, missing files and links outside the installation have no local match.
			continue
		}
		rel := filepath.ToSlash(path)
		found := actionMatches(root, rel, rel, info, candidates)
		if len(found) == 0 {
			// Dash generally lists the destination, not the symlink. Prefer
			// direct matches when present (notably unpacked AppRun links).
			if resolved := resolvedActionPath(root, path, info); resolved != rel && resolved != "" {
				found = actionMatches(root, rel, resolved, info, candidates)
			}
		}
		if len(found) == 0 {
			found = append(found, butlerd.ActionMatch{RelativePath: rel})
		}
		matches = append(matches, found...)
	}
	return matches
}

// Resolve both paths because the install folder itself may be a symlink.
// Use the result only to look up inventory entries, after confirming that
// the same file is still reachable through the confined root.
func resolvedActionPath(root *os.Root, path string, info os.FileInfo) string {
	base, err := filepath.EvalSymlinks(root.Name())
	if err != nil {
		return ""
	}
	target, err := filepath.EvalSymlinks(filepath.Join(base, path))
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	other, err := root.Stat(rel)
	if err != nil || !os.SameFile(info, other) {
		return ""
	}
	return filepath.ToSlash(rel)
}

func actionMatches(root *os.Root, entry, resolved string, info os.FileInfo, candidates []*dash.Candidate) []butlerd.ActionMatch {
	var matches []butlerd.ActionMatch
	for _, c := range candidates {
		suffix, ok := actionSuffix(root, resolved, info, c)
		if !ok {
			continue
		}
		// Preserve the manifest's entry point while sharing the scanned
		// candidate, including every flavor of a fused executable.
		relativePath := c.Path
		if entry != resolved {
			relativePath = filepath.ToSlash(filepath.Join(entry, suffix))
		}
		matches = append(matches, butlerd.ActionMatch{RelativePath: relativePath, Candidate: c})
	}
	return matches
}

// actionSuffix returns the path below a folder action, or an empty suffix
// for an exact match. Only payloads are offered through a containing folder.
func actionSuffix(root *os.Root, rel string, info os.FileInfo, c *dash.Candidate) (string, bool) {
	if c.Path == rel {
		return "", true
	}
	path, suffix := c.Path, ""
	if info.IsDir() && c.IsPayload() {
		if rel == "." {
			return path, true
		}
		// Compare the ancestor at the action's depth, retaining the
		// original spelling of the remainder for the launch path.
		for range strings.Count(path, "/") - strings.Count(rel, "/") {
			path = path[:strings.LastIndexByte(path, '/')]
		}
		suffix = strings.TrimPrefix(c.Path[len(path):], "/")
	}
	if path == rel {
		return suffix, true
	}
	if !strings.EqualFold(path, rel) {
		return "", false
	}
	// A case-only difference may refer to a different file on this volume.
	other, err := root.Stat(filepath.FromSlash(path))
	return suffix, err == nil && os.SameFile(info, other)
}
