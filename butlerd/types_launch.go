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

	// Deprecated. Use compatibilityLayers to see how the target can run
	// and the strategy's candidate to identify the executable.
	Host LaunchHost `json:"host"`

	// Available compatibility layers in preference order. Empty when
	// the target runs directly.
	CompatibilityLayers []CompatibilityLayer `json:"compatibilityLayers"`

	// Detailed launch strategy
	Strategy *StrategyResult `json:"strategy"`
}

type LaunchHost struct {
	// os + arch, e.g. windows-i386, linux-amd64
	Runtime ox.Runtime `json:"runtime"`
}

// A compatibility layer runs executables built for another platform.
type CompatibilityLayer struct {
	// Name used in launch requests and cave settings, e.g. "wine" or "umu".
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
)
