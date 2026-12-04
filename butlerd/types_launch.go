package butlerd

import (
	"fmt"
	"strings"

	"github.com/itchio/dash"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/ox"
)

type LaunchTarget struct {
	// The manifest action corresponding to this launch target.
	// For implicit launch targets, a minimal one will be generated.
	Action *manifest.Action `json:"action"`

	// Deprecated. The runtime the target is run as: its first runner's
	// when it has runners, otherwise the machine's. Clients should tell
	// how a target runs from runners, and what it is from the strategy's
	// candidate.
	Host LaunchHost `json:"host"`

	// What this target can be run through when the machine doesn't run
	// it by itself, preferred first. Empty when the machine runs it.
	Runners []LaunchRunner `json:"runners"`

	// Detailed launch strategy
	Strategy *StrategyResult `json:"strategy"`
}

type LaunchHost struct {
	// os + arch, e.g. windows-i386, linux-amd64
	Runtime ox.Runtime `json:"runtime"`
}

// Something a launch target is run through because the machine can't run
// it by itself, like wine for a windows executable. What kind of target
// it is for is told by the target's own strategy and candidate.
type LaunchRunner struct {
	// Identifies the runner, for example "wine". This is the name a
	// cave's runner setting takes.
	Name string `json:"name"`
}

type StrategyResult struct {
	// Name of launch strategy used for launch target
	Strategy LaunchStrategy `json:"strategy"`

	// Absolute filesystem path of the target.
	FullTargetPath string `json:"fullTargetPath"`

	// If a local file, result of dash configure
	// @optional
	Candidate *dash.Candidate `json:"candidate,omitempty"`
}

func (sr *StrategyResult) String() string {
	var lines []string
	lines = append(lines, fmt.Sprintf("| (%s) (%s)", sr.FullTargetPath, sr.Strategy))
	if sr.Candidate != nil {
		lines = append(lines, sr.Candidate.String())
	}
	var explanation string
	switch sr.Strategy {
	case LaunchStrategyHTML:
		explanation = "☁ Will be opened as HTML5 app"
	case LaunchStrategyNative:
		explanation = "↗ Will be launched as a native application"
	case LaunchStrategyShell:
		explanation = "🗁 Will be opened in file manager"
	case LaunchStrategyURL:
		explanation = "🗏 Will be opened in browser, as web page"
	case LaunchStrategyRuntime:
		explanation = "▶ Will be run by the client with its own runtime"
	default:
		explanation = "(Unknown strategy)"
	}
	lines = append(lines, "|-- "+explanation)
	return strings.Join(lines, "\n")
}

type LaunchStrategy string

const (
	LaunchStrategyUnknown LaunchStrategy = ""
	LaunchStrategyNative  LaunchStrategy = "native"
	LaunchStrategyHTML    LaunchStrategy = "html"
	LaunchStrategyURL     LaunchStrategy = "url"
	LaunchStrategyShell   LaunchStrategy = "shell"
	// A payload (ROM, .love, Godot pack, ...) the client said it has a
	// runtime for. FullTargetPath is the file or folder to run, and
	// Candidate carries the flavor, engine, and version. Butler has no
	// launcher for this strategy: the client runs it.
	LaunchStrategyRuntime LaunchStrategy = "runtime"
)
