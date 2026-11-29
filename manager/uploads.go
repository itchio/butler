package manager

import (
	"regexp"
	"sort"
	"strings"

	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/headway/state"
	"github.com/itchio/ox"
)

type uploadFilter struct {
	consumer *state.Consumer
	runtime  ox.Runtime
	runners  []Runner
	game     *itchio.Game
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
// runners can use, best first.
func NarrowDownUploads(consumer *state.Consumer, game *itchio.Game, uploads []*itchio.Upload, runtime ox.Runtime, runners []Runner) *NarrowDownUploadsResult {
	consumer.Debugf("Filtering for %v with %d runners", runtime, len(runners))

	uf := &uploadFilter{
		consumer: consumer,
		runtime:  runtime,
		runners:  runners,
		game:     game,
	}

	return uf.narrowDownUploads(uploads)
}

func (uf *uploadFilter) canRun(p itchio.Platforms) bool {
	if IsCompatible(p, uf.runtime) {
		return true
	}
	for _, runner := range uf.runners {
		if IsCompatible(p, ox.Runtime{Platform: runner.Platform}) {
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

type scoredUpload struct {
	score  int64
	upload *itchio.Upload
}

var (
	preferredFormatRegexp     = regexp.MustCompile(`\.(zip)$`)
	usuallySourceFormatRegexp = regexp.MustCompile(`\.tar\.(gz|bz2|xz)$`)
)

func (uf *uploadFilter) scoreUpload(upload *itchio.Upload, index int) *scoredUpload {
	filename := strings.ToLower(upload.Filename)
	var score int64 = 500 - int64(index)

	if preferredFormatRegexp.MatchString(filename) {
		// Preferred formats
		score += 100
	} else if usuallySourceFormatRegexp.MatchString(filename) {
		// Usually not what you want (usually set of sources on Linux)
		score -= 100
	}

	// We prefer things we can launch
	if upload.Type == "default" {
		score += 400
	}

	// Demos are penalized (if we have access to non-demo files)
	if upload.Demo {
		score -= 500
	}

	score += ExclusivityScore(upload.Platforms, uf.runtime)

	// what the machine runs itself comes before what needs a runner,
	// however many other platforms it also lists
	if upload.Type == "default" && !IsCompatible(upload.Platforms, uf.runtime) {
		score -= 300
	}

	return &scoredUpload{
		score:  score,
		upload: upload,
	}
}

type highestScoreFirst struct {
	els []*scoredUpload
}

var _ sort.Interface = (*highestScoreFirst)(nil)

func (hsf *highestScoreFirst) Len() int {
	return len(hsf.els)
}

func (hsf *highestScoreFirst) Less(i, j int) bool {
	return hsf.els[i].score > hsf.els[j].score
}

func (hsf *highestScoreFirst) Swap(i, j int) {
	hsf.els[i], hsf.els[j] = hsf.els[j], hsf.els[i]
}

func (uf *uploadFilter) sortUploads(uploads []*itchio.Upload) []*itchio.Upload {
	var scoredUploads []*scoredUpload

	for index, u := range uploads {
		scoredUploads = append(scoredUploads, uf.scoreUpload(u, index))
	}

	sort.Stable(&highestScoreFirst{scoredUploads})

	var res []*itchio.Upload
	for _, su := range scoredUploads {
		res = append(res, su.upload)
	}

	return res
}

func (uf *uploadFilter) excludeWrongArch(uploads []*itchio.Upload) []*itchio.Upload {
	uploads = excludeWrongArchFor(uploads, uf.runtime.Platform, uf.runtime.Is64)

	// a runner only gets a say on uploads the machine can't run itself
	native := func(u *itchio.Upload) bool {
		return IsCompatible(u.Platforms, uf.runtime)
	}
	for _, runner := range uf.runners {
		kept := make(map[*itchio.Upload]bool)
		for _, u := range excludeWrongArchFor(excludeUploads(uploads, native), runner.Platform, runner.Is64) {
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
