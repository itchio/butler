package launch

import (
	"context"
	"os"
	"path/filepath"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/butler/filtering"
	"github.com/itchio/butler/manager"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/lake/tlc"
	"github.com/itchio/pelican"
	"github.com/pkg/errors"

	"github.com/itchio/dash"
)

type LauncherParams struct {
	RequestContext *butlerd.RequestContext
	Ctx            context.Context

	WorkingDirectory string

	// If relative, it's relative to the WorkingDirectory
	FullTargetPath string

	// May be nil
	PeInfo *pelican.PeInfo

	// May be nil
	Candidate *dash.Candidate

	// Lazily computed
	installContainer *tlc.Container

	// May be nil
	AppManifest *manifest.Manifest

	// May be nil
	Action *manifest.Action

	// If true, enable sandbox
	Sandbox bool

	// Sandbox configuration options (may be nil)
	SandboxOptions *butlerd.SandboxOptions

	// Additional command-line arguments
	Args []string

	// Additional environment variables
	Env map[string]string

	// User-provided command template applied after runtime and host wrappers.
	CommandTemplate string

	PrereqsDir    string
	ForcePrereqs  bool
	Access        *operate.GameAccess
	InstallFolder string
	// Nil when the target runs directly.
	CompatibilityLayer *manager.CompatibilityLayer
	// The folder to use as the Windows prefix when launching with umu.
	// Wine does not use it.
	PrefixFolder string

	SessionStarted func()
}

// cf. https://github.com/itchio/itch/issues/1751
var ignoredInstallContainerPatterns = []string{
	"node_modules",
}

func (lp *LauncherParams) GetInstallContainer() (*tlc.Container, error) {
	if lp.installContainer == nil {
		var err error
		lp.installContainer, err = tlc.WalkDir(lp.Ctx, lp.InstallFolder, tlc.WalkOpts{
			Filter: func(name string) tlc.FilterResult {
				if filtering.FilterPaths(name) == tlc.FilterIgnore {
					return tlc.FilterIgnore
				}

				for _, pattern := range ignoredInstallContainerPatterns {
					match, _ := filepath.Match(pattern, name)
					if match {
						return tlc.FilterIgnore
					}
				}

				return tlc.FilterKeep
			},
		})
		if err != nil {
			return nil, errors.WithStack(err)
		}
	}
	return lp.installContainer, nil
}

func (lp *LauncherParams) SniffFile(fileEntry *tlc.File) (*dash.Candidate, error) {
	f, err := os.Open(filepath.Join(lp.InstallFolder, fileEntry.Path))
	if err != nil {
		return nil, errors.WithStack(err)
	}
	defer f.Close()

	stats, err := f.Stat()
	if err != nil {
		return nil, errors.WithStack(err)
	}

	candidate, err := dash.Sniff(f, fileEntry.Path, stats.Size())
	if err != nil {
		return nil, errors.WithStack(err)
	}

	return candidate, nil
}

type Launcher interface {
	Do(params LauncherParams) error
}

// sessionTrackingLauncher lets a launcher declare whether butler can observe
// its game as a process. Not implementing it defaults to tracking (true).
type sessionTrackingLauncher interface {
	TracksSession() bool
}

func launcherTracksSession(launcher Launcher) bool {
	if l, ok := launcher.(sessionTrackingLauncher); ok {
		return l.TracksSession()
	}
	return true
}

var launchers = make(map[butlerd.LaunchStrategy]Launcher)

func RegisterLauncher(strategy butlerd.LaunchStrategy, launcher Launcher) {
	launchers[strategy] = launcher
}
