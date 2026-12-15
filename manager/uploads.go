package manager

import (
	"regexp"
	"slices"
	"strings"

	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/headway/state"
	"github.com/itchio/ox"
)

type uploadFilter struct {
	consumer *state.Consumer
	runtime  ox.Runtime
	layers   []CompatibilityLayer
	game     *itchio.Game
	// keep both the 32 and the 64-bit build when a game has the two and
	// both can run
	anyArch bool
}

type NarrowDownUploadsResult struct {
	InitialUploads []*itchio.Upload
	Uploads        []*itchio.Upload
	// Uploads that were filtered out (untagged, wrong platform,
	// wrong format or wrong arch), in their original order
	IncompatibleUploads []*itchio.Upload
	HadWrongFormat      bool
	HadWrongArch        bool
}

// NarrowDownUploads keeps the uploads a machine with the given runtime and
// layers can use, best first.
func NarrowDownUploads(consumer *state.Consumer, game *itchio.Game, uploads []*itchio.Upload, runtime ox.Runtime, layers []CompatibilityLayer) *NarrowDownUploadsResult {
	consumer.Debugf("Filtering for %v with %d compatibility layers", runtime, len(layers))

	uf := &uploadFilter{
		consumer: consumer,
		runtime:  runtime,
		layers:   layers,
		game:     game,
	}

	return uf.narrowDownUploads(uploads)
}

// NarrowDownUpdates is NarrowDownUploads for what an installed upload
// could be updated to. Where both the 32 and the 64-bit build of a game
// can run, it keeps the two: which one is the update depends on what is
// installed.
func NarrowDownUpdates(consumer *state.Consumer, game *itchio.Game, uploads []*itchio.Upload, runtime ox.Runtime, layers []CompatibilityLayer) *NarrowDownUploadsResult {
	uf := &uploadFilter{
		consumer: consumer,
		runtime:  runtime,
		layers:   layers,
		game:     game,
		anyArch:  true,
	}

	return uf.narrowDownUploads(uploads)
}

func (uf *uploadFilter) canRun(p itchio.Platforms) bool {
	if IsCompatible(p, uf.runtime) {
		return true
	}
	for _, layer := range uf.layers {
		if IsCompatible(p, ox.Runtime{Platform: layer.Platform}) {
			return true
		}
	}
	return false
}

func (uf *uploadFilter) narrowDownUploads(uploads []*itchio.Upload) *NarrowDownUploadsResult {
	platformUploads := uf.excludeWrongPlatform(uploads)
	formatUploads := uf.excludeWrongFormat(platformUploads)
	hadWrongFormat := len(formatUploads) < len(platformUploads)

	archUploads := uf.excludeWrongArch(formatUploads)
	hadWrongArch := len(archUploads) < len(formatUploads)

	sortedUploads := uf.sortUploads(archUploads)

	// everything that didn't survive narrowing, in original order
	kept := make(map[*itchio.Upload]bool, len(sortedUploads))
	for _, u := range sortedUploads {
		kept[u] = true
	}
	var incompatibleUploads []*itchio.Upload
	for _, u := range uploads {
		if !kept[u] {
			incompatibleUploads = append(incompatibleUploads, u)
		}
	}

	return &NarrowDownUploadsResult{
		InitialUploads:      uploads,
		Uploads:             sortedUploads,
		IncompatibleUploads: incompatibleUploads,
		HadWrongFormat:      hadWrongFormat,
		HadWrongArch:        hadWrongArch,
	}
}

func (uf *uploadFilter) excludeWrongPlatform(uploads []*itchio.Upload) []*itchio.Upload {
	consumer := uf.consumer

	switch uf.game.Classification {
	case itchio.GameClassificationGame, itchio.GameClassificationTool:
		// apply regular filters
		consumer.Debugf("Classification is %q, applying platform filters", uf.game.Classification)
	default:
		// don't filter anything, cf. https://github.com/itchio/itch/issues/1958
		consumer.Debugf("Classification is %q, not applying platform filters", uf.game.Classification)
		return uploads
	}

	var res []*itchio.Upload

	for _, u := range uploads {
		switch u.Type {
		case "default":
			if uf.canRun(u.Platforms) {
				consumer.Debugf("We can run upload with platforms %+v", u.Platforms)
			} else {
				consumer.Debugf("We can *NOT* run upload with platforms %+v", u.Platforms)

				// executable and not compatible with us? that's a skip
				continue
			}
		default:
			// soundtracks, books etc. - that's all good
		}

		res = append(res, u)
	}

	return res
}

var knownBadFormatRegexp = regexp.MustCompile(`(?i)\.(rpm|deb|pkg)$`)

func (uf *uploadFilter) excludeWrongFormat(uploads []*itchio.Upload) []*itchio.Upload {
	var res []*itchio.Upload

	for _, u := range uploads {
		if knownBadFormatRegexp.MatchString(u.Filename) {
			// package managers that don't have a silent flow are bad, sorry :(
			continue
		}

		res = append(res, u)
	}

	return res
}

var (
	preferredFormatRegexp     = regexp.MustCompile(`\.(zip)$`)
	usuallySourceFormatRegexp = regexp.MustCompile(`\.tar\.(gz|bz2|xz)$`)
)

// uploadPreferences are what makes one upload a better pick than another,
// most important first. Each returns a rank, lower is better; the first
// one that tells two uploads apart decides, and uploads they all rank the
// same keep the order the developer gave them.
func (uf *uploadFilter) uploadPreferences() []func(u *itchio.Upload) int {
	return []func(u *itchio.Upload) int{
		// things we can launch, before soundtracks, books and so on
		func(u *itchio.Upload) int {
			return rank(u.Type != itchio.UploadTypeDefault && u.Type != itchio.UploadTypeHTML)
		},
		// full versions before demos
		func(u *itchio.Upload) int {
			return rank(u.Demo)
		},
		// what the machine runs itself, before what needs a compatibility layer
		func(u *itchio.Upload) int {
			return rank(u.Type == itchio.UploadTypeDefault && !IsCompatible(u.Platforms, uf.runtime))
		},
		// downloadable builds before web ones
		func(u *itchio.Upload) int {
			return rank(u.Type != itchio.UploadTypeDefault)
		},
		// uploads made for fewer other platforms
		func(u *itchio.Upload) int {
			return OtherPlatforms(u.Platforms, uf.runtime)
		},
		// zip first, and last what is usually a set of sources on linux
		func(u *itchio.Upload) int {
			filename := strings.ToLower(u.Filename)
			switch {
			case preferredFormatRegexp.MatchString(filename):
				return 0
			case usuallySourceFormatRegexp.MatchString(filename):
				return 2
			}
			return 1
		},
	}
}

func rank(worse bool) int {
	if worse {
		return 1
	}
	return 0
}

func (uf *uploadFilter) sortUploads(uploads []*itchio.Upload) []*itchio.Upload {
	preferences := uf.uploadPreferences()

	res := slices.Clone(uploads)
	slices.SortStableFunc(res, func(a, b *itchio.Upload) int {
		for _, preference := range preferences {
			if d := preference(a) - preference(b); d != 0 {
				return d
			}
		}
		return 0
	})
	return res
}

func (uf *uploadFilter) excludeWrongArch(uploads []*itchio.Upload) []*itchio.Upload {
	// 64-bit runs both, so there is only a wrong one on 32-bit
	skip := func(is64 bool) bool {
		return uf.anyArch && is64
	}

	if !skip(uf.runtime.Is64) {
		uploads = excludeWrongArchFor(uploads, uf.runtime.Platform, uf.runtime.Is64)
	}

	// a compatibility layer only gets a say on uploads the machine can't run itself
	native := func(u *itchio.Upload) bool {
		return IsCompatible(u.Platforms, uf.runtime)
	}
	for _, layer := range uf.layers {
		if skip(layer.Is64) {
			continue
		}
		kept := make(map[*itchio.Upload]bool)
		for _, u := range excludeWrongArchFor(excludeUploads(uploads, native), layer.Platform, layer.Is64) {
			kept[u] = true
		}
		uploads = excludeUploads(uploads, func(u *itchio.Upload) bool {
			return !native(u) && !kept[u]
		})
	}
	return uploads
}

func excludeWrongArchFor(uploads []*itchio.Upload, platform ox.Platform, is64 bool) []*itchio.Upload {
	switch platform {
	case ox.PlatformWindows:
		if is64 {
			// on windows 64-bit, if we have both archs, exclude 32-bit builds
			if hasUploadsMatching(uploads, uploadIsWin64) {
				return excludeUploads(uploads, uploadIsWin32)
			}
		} else {
			// on windows 32-bit, if we have 32-bit builds, exclude 64-bit builds
			if hasUploadsMatching(uploads, uploadIsWin32) {
				return excludeUploads(uploads, uploadIsWin64)
			}
		}

	case ox.PlatformLinux:
		if is64 {
			// on 64-bit, if we have 64-bit builds, exclude 32-bit builds
			if hasUploadsMatching(uploads, uploadIsLinux64) {
				return excludeUploads(uploads, uploadIsLinux32)
			}
		} else {
			// on 32-bit, if we have 32-bit builds, exclude 64-bit builds
			if hasUploadsMatching(uploads, uploadIsLinux32) {
				return excludeUploads(uploads, uploadIsLinux64)
			}
		}
	}

	return uploads
}

func uploadIsLinux32(upload *itchio.Upload) bool {
	return upload.Platforms.Linux == itchio.Architectures386
}

func uploadIsLinux64(upload *itchio.Upload) bool {
	return upload.Platforms.Linux == itchio.ArchitecturesAmd64
}

func uploadIsWin32(upload *itchio.Upload) bool {
	return upload.Platforms.Windows == itchio.Architectures386
}

func uploadIsWin64(upload *itchio.Upload) bool {
	return upload.Platforms.Windows == itchio.ArchitecturesAmd64
}

func excludeUploads(uploads []*itchio.Upload, f func(u *itchio.Upload) bool) []*itchio.Upload {
	var res []*itchio.Upload
	for _, u := range uploads {
		if f(u) {
			continue
		}
		res = append(res, u)
	}
	return res
}

func hasUploadsMatching(uploads []*itchio.Upload, f func(u *itchio.Upload) bool) bool {
	for _, u := range uploads {
		if f(u) {
			return true
		}
	}

	return false
}
