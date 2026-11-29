package manager

import (
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/ox"
)

func IsCompatible(p itchio.Platforms, rt ox.Runtime) bool {
	switch rt.Platform {
	case ox.PlatformLinux:
		return p.Linux != ""
	case ox.PlatformOSX:
		return p.OSX != ""
	case ox.PlatformWindows:
		return p.Windows != ""
	}

	return false
}

// OtherPlatforms counts the platforms an upload is for besides the
// runtime's own.
func OtherPlatforms(p itchio.Platforms, rt ox.Runtime) int {
	count := 0
	if p.Linux != "" && rt.Platform != ox.PlatformLinux {
		count++
	}
	if p.OSX != "" && rt.Platform != ox.PlatformOSX {
		count++
	}
	if p.Windows != "" && rt.Platform != ox.PlatformWindows {
		count++
	}
	return count
}
