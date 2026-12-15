package manager_test

import (
	"slices"
	"testing"

	"github.com/itchio/headway/state"
	"github.com/itchio/ox"

	"github.com/itchio/butler/manager"
	itchio "github.com/itchio/go-itchio"
	"github.com/stretchr/testify/assert"
)

func makeTestConsumer(t *testing.T) *state.Consumer {
	return &state.Consumer{
		OnMessage: func(lvl string, msg string) {
			t.Helper()
			t.Logf("[%s] %s", lvl, msg)
		},
	}
}

func Test_NarrowDownUploads_FormatBlacklist(t *testing.T) {
	consumer := makeTestConsumer(t)

	game := &itchio.Game{
		Classification: itchio.GameClassificationGame,
	}

	ndu := func(uploads []*itchio.Upload, runtime ox.Runtime) *manager.NarrowDownUploadsResult {
		return manager.NarrowDownUploads(consumer, game, uploads, runtime, nil)
	}

	debrpm := []*itchio.Upload{
		{
			Platforms: itchio.Platforms{Linux: "all"},
			Filename:  "wrong.deb",
			Type:      "default",
		},
		{
			Platforms: itchio.Platforms{Linux: "all"},
			Filename:  "nope.rpm",
			Type:      "default",
		},
	}

	linux64 := ox.Runtime{
		Platform: ox.PlatformLinux,
		Is64:     true,
	}

	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		HadWrongFormat:      true,
		HadWrongArch:        false,
		Uploads:             nil,
		IncompatibleUploads: debrpm,
		InitialUploads:      debrpm,
	}, ndu(debrpm, linux64), "blacklist .deb and .rpm files")
}

func Test_NarrowDownUploads(t *testing.T) {
	consumer := makeTestConsumer(t)

	game := &itchio.Game{
		Classification: itchio.GameClassificationGame,
	}

	ndu := func(uploads []*itchio.Upload, runtime ox.Runtime) *manager.NarrowDownUploadsResult {
		return manager.NarrowDownUploads(consumer, game, uploads, runtime, nil)
	}

	linux64 := ox.Runtime{
		Platform: ox.PlatformLinux,
		Is64:     true,
	}

	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		HadWrongFormat: false,
		HadWrongArch:   false,
		Uploads:        nil,
		InitialUploads: nil,
	}, ndu(nil, linux64), "empty is empty")

	mac64 := ox.Runtime{
		Platform: ox.PlatformOSX,
		Is64:     true,
	}

	blacklistPkg := []*itchio.Upload{
		{
			Platforms: itchio.Platforms{OSX: "all"},
			Filename:  "super-mac-game.pkg",
			Type:      "default",
		},
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		HadWrongFormat:      true,
		HadWrongArch:        false,
		Uploads:             nil,
		IncompatibleUploads: blacklistPkg,
		InitialUploads:      blacklistPkg,
	}, ndu(blacklistPkg, mac64), "blacklist .pkg files")

	love := &itchio.Upload{
		Platforms: itchio.Platforms{OSX: "all", Linux: "all", Windows: "all"},
		Filename:  "no-really-all-platforms.love",
		Type:      "default",
	}

	excludeUntagged := []*itchio.Upload{
		love,
		{
			Filename: "untagged-all-platforms.zip",
			Type:     "default",
		},
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads:      excludeUntagged,
		Uploads:             []*itchio.Upload{love},
		IncompatibleUploads: []*itchio.Upload{excludeUntagged[1]},
		HadWrongFormat:      false,
		HadWrongArch:        false,
	}, ndu(excludeUntagged, linux64), "exclude untagged, flag it")

	sources := &itchio.Upload{
		Platforms: itchio.Platforms{OSX: "all", Linux: "all", Windows: "all"},
		Filename:  "sources.tar.gz",
		Type:      "default",
	}

	linuxBinary := &itchio.Upload{
		Platforms: itchio.Platforms{Linux: "all"},
		Filename:  "binary.zip",
		Type:      "default",
	}

	linuxBinary2 := &itchio.Upload{
		Platforms: itchio.Platforms{Linux: "all"},
		Filename:  "binary2.zip",
		Type:      "default",
	}

	html := &itchio.Upload{
		Filename: "twine-is-not-a-twemulator.zip",
		Type:     "html",
	}

	preferLinuxBin := []*itchio.Upload{
		linuxBinary,
		sources,
		html,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: preferLinuxBin,
		Uploads: []*itchio.Upload{
			linuxBinary,
			sources,
			html,
		},
		HadWrongFormat: false,
		HadWrongArch:   false,
	}, ndu(preferLinuxBin, linux64), "prefer linux binary")

	keepOrder := []*itchio.Upload{
		linuxBinary,
		linuxBinary2,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: keepOrder,
		Uploads: []*itchio.Upload{
			linuxBinary,
			linuxBinary2,
		},
		HadWrongFormat: false,
		HadWrongArch:   false,
	}, ndu(keepOrder, linux64), "preserves API order")

	windowsNaked := &itchio.Upload{
		Platforms: itchio.Platforms{Windows: "all"},
		Filename:  "gamemaker-stuff-probably.exe",
		Type:      "default",
	}

	windowsPortable := &itchio.Upload{
		Platforms: itchio.Platforms{Windows: "all"},
		Filename:  "portable-build.zip",
		Type:      "default",
	}

	windows32 := ox.Runtime{
		Platform: ox.PlatformWindows,
		Is64:     false,
	}

	preferWinPortable := []*itchio.Upload{
		html,
		windowsPortable,
		windowsNaked,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: preferWinPortable,
		Uploads: []*itchio.Upload{
			windowsPortable,
			windowsNaked,
			html,
		},
		HadWrongFormat: false,
		HadWrongArch:   false,
	}, ndu(preferWinPortable, windows32), "prefer windows portable, then naked")

	windowsDemo := &itchio.Upload{
		Platforms: itchio.Platforms{Windows: "all"},
		Demo:      true,
		Filename:  "windows-demo.zip",
		Type:      "default",
	}

	penalizeDemos := []*itchio.Upload{
		windowsDemo,
		windowsPortable,
		windowsNaked,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: penalizeDemos,
		Uploads: []*itchio.Upload{
			windowsPortable,
			windowsNaked,
			windowsDemo,
		},
		HadWrongFormat: false,
		HadWrongArch:   false,
	}, ndu(penalizeDemos, windows32), "penalize demos")

	windows64 := ox.Runtime{
		Platform: ox.PlatformWindows,
		Is64:     true,
	}

	loveWin := &itchio.Upload{
		Platforms: itchio.Platforms{Windows: "all"},
		Filename:  "win32.zip",
		Type:      "default",
	}

	loveMac := &itchio.Upload{
		Platforms: itchio.Platforms{OSX: "all"},
		Filename:  "mac64.zip",
		Type:      "default",
	}

	loveAll := &itchio.Upload{
		Platforms: itchio.Platforms{Windows: "all", Linux: "all", OSX: "all"},
		Filename:  "universal.zip",
		Type:      "default",
	}

	preferExclusive := []*itchio.Upload{
		loveAll,
		loveWin,
		loveMac,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: preferExclusive,
		Uploads: []*itchio.Upload{
			loveWin,
			loveAll,
		},
		IncompatibleUploads: []*itchio.Upload{loveMac},
		HadWrongFormat:      false,
		HadWrongArch:        false,
	}, ndu(preferExclusive, windows64), "prefer builds exclusive to platform")

	universalUpload := &itchio.Upload{
		Platforms: itchio.Platforms{Linux: "all"},
		Filename:  "Linux 32+64bit.tar.bz2",
		Type:      "default",
	}
	dontExcludeUniversal := []*itchio.Upload{
		universalUpload,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: dontExcludeUniversal,
		Uploads:        dontExcludeUniversal,
	}, ndu(dontExcludeUniversal, linux64), "don't exclude universal builds on 64-bit")

	linux32 := ox.Runtime{
		Platform: ox.PlatformLinux,
		Is64:     false,
	}
	assert.EqualValues(t, &manager.NarrowDownUploadsResult{
		InitialUploads: dontExcludeUniversal,
		Uploads:        dontExcludeUniversal,
	}, ndu(dontExcludeUniversal, linux32), "don't exclude universal builds on 32-bit")

	{
		linux32Upload := &itchio.Upload{
			Platforms: itchio.Platforms{Linux: "386"},
			Filename:  "linux-386.tar.bz2",
			Type:      "default",
		}
		linux64Upload := &itchio.Upload{
			Platforms: itchio.Platforms{Linux: "amd64"},
			Filename:  "linux-amd64.tar.bz2",
			Type:      "default",
		}

		bothLinuxUploads := []*itchio.Upload{
			linux32Upload,
			linux64Upload,
		}

		assert.EqualValues(t, &manager.NarrowDownUploadsResult{
			InitialUploads:      bothLinuxUploads,
			Uploads:             []*itchio.Upload{linux64Upload},
			IncompatibleUploads: []*itchio.Upload{linux32Upload},
			HadWrongArch:        true,
		}, ndu(bothLinuxUploads, linux64), "do exclude 32-bit on 64-bit linux, if we have both")

		assert.EqualValues(t, &manager.NarrowDownUploadsResult{
			InitialUploads:      bothLinuxUploads,
			Uploads:             []*itchio.Upload{linux32Upload},
			IncompatibleUploads: []*itchio.Upload{linux64Upload},
			HadWrongArch:        true,
		}, ndu(bothLinuxUploads, linux32), "do exclude 64-bit on 32-bit linux, if we have both")
	}

	{
		windows32Upload := &itchio.Upload{
			Platforms: itchio.Platforms{Windows: "386"},
			Filename:  "Super Duper UE4 Game x86.rar",
			Type:      "default",
		}
		windows64Upload := &itchio.Upload{
			Platforms: itchio.Platforms{Windows: "amd64"},
			Filename:  "Super Duper UE4 Game x64.rar",
			Type:      "default",
		}

		bothWindowsUploads := []*itchio.Upload{
			windows32Upload,
			windows64Upload,
		}

		assert.EqualValues(t, &manager.NarrowDownUploadsResult{
			InitialUploads:      bothWindowsUploads,
			Uploads:             []*itchio.Upload{windows64Upload},
			IncompatibleUploads: []*itchio.Upload{windows32Upload},
			HadWrongArch:        true,
		}, ndu(bothWindowsUploads, windows64), "do exclude 32-bit on 64-bit windows, if we have both")

		assert.EqualValues(t, &manager.NarrowDownUploadsResult{
			InitialUploads:      bothWindowsUploads,
			Uploads:             []*itchio.Upload{windows32Upload},
			IncompatibleUploads: []*itchio.Upload{windows64Upload},
			HadWrongArch:        true,
		}, ndu(bothWindowsUploads, windows32), "do exclude 64-bit on 32-bit windows, if we have both")
	}
}

func Test_NarrowDownUploads_CompatibilityLayer(t *testing.T) {
	consumer := makeTestConsumer(t)
	game := &itchio.Game{Classification: itchio.GameClassificationGame}

	linux64 := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}
	wine := []manager.CompatibilityLayer{{Platform: ox.PlatformWindows, Is64: true}}

	windows32 := &itchio.Upload{Platforms: itchio.Platforms{Windows: "386"}, Filename: "game-win32.zip", Type: "default"}
	windows64 := &itchio.Upload{Platforms: itchio.Platforms{Windows: "amd64"}, Filename: "game-win64.zip", Type: "default"}
	linux := &itchio.Upload{Platforms: itchio.Platforms{Linux: "all"}, Filename: "game-linux.zip", Type: "default"}
	mac := &itchio.Upload{Platforms: itchio.Platforms{OSX: "all"}, Filename: "game-mac.zip", Type: "default"}
	uploads := []*itchio.Upload{windows32, windows64, mac, linux}

	res := manager.NarrowDownUploads(consumer, game, uploads, linux64, nil)
	assert.Equal(t, []*itchio.Upload{linux}, res.Uploads, "windows uploads need a compatibility layer")

	res = manager.NarrowDownUploads(consumer, game, uploads, linux64, wine)
	assert.Equal(t, []*itchio.Upload{linux, windows64}, res.Uploads, "the native upload comes before the one the layer handles")
	assert.Equal(t, []*itchio.Upload{windows32, mac}, res.IncompatibleUploads)

	res = manager.NarrowDownUpdates(consumer, game, uploads, linux64, wine)
	assert.Equal(t, []*itchio.Upload{linux, windows32, windows64}, res.Uploads, "an update can be to either architecture")

	windows32bit := ox.Runtime{Platform: ox.PlatformWindows}
	res = manager.NarrowDownUpdates(consumer, game, uploads, windows32bit, nil)
	assert.Equal(t, []*itchio.Upload{windows32}, res.Uploads, "but not to a 64-bit build on a 32-bit machine")

	universal := &itchio.Upload{Platforms: itchio.Platforms{Linux: "all", OSX: "all", Windows: "all"}, Filename: "game-universal.zip", Type: "default"}
	res = manager.NarrowDownUploads(consumer, game, []*itchio.Upload{windows64, universal}, linux64, wine)
	assert.Equal(t, []*itchio.Upload{universal, windows64}, res.Uploads, "an upload for every platform still runs natively")

	linuxAndWin32 := &itchio.Upload{Platforms: itchio.Platforms{Linux: "amd64", Windows: "386"}, Filename: "game-multi.zip", Type: "default"}
	res = manager.NarrowDownUploads(consumer, game, []*itchio.Upload{linuxAndWin32, windows64}, linux64, wine)
	assert.Equal(t, []*itchio.Upload{linuxAndWin32, windows64}, res.Uploads, "the layer's arch doesn't exclude a native upload")
}

func Test_NarrowDownUploads_Order(t *testing.T) {
	consumer := makeTestConsumer(t)
	game := &itchio.Game{Classification: itchio.GameClassificationGame}

	linux64 := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}
	wine := []manager.CompatibilityLayer{{Platform: ox.PlatformWindows, Is64: true}}

	linux := itchio.Platforms{Linux: "all"}
	windows := itchio.Platforms{Windows: "all"}

	// each upload loses to the one before it on a single preference
	want := []*itchio.Upload{
		{Filename: "linux.zip", Type: "default", Platforms: linux},
		{Filename: "linux.rar", Type: "default", Platforms: linux},
		{Filename: "linux.tar.gz", Type: "default", Platforms: linux},
		{Filename: "linux-and-mac.zip", Type: "default", Platforms: itchio.Platforms{Linux: "all", OSX: "all"}},
		{Filename: "web.zip", Type: "html"},
		{Filename: "windows.zip", Type: "default", Platforms: windows},
		{Filename: "linux-demo.zip", Type: "default", Platforms: linux, Demo: true},
		{Filename: "soundtrack.zip", Type: "soundtrack"},
	}

	uploads := slices.Clone(want)
	slices.Reverse(uploads)

	res := manager.NarrowDownUploads(consumer, game, uploads, linux64, wine)
	var got, wanted []string
	for _, u := range res.Uploads {
		got = append(got, u.Filename)
	}
	for _, u := range want {
		wanted = append(wanted, u.Filename)
	}
	assert.Equal(t, wanted, got)
}
