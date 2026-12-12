package integrate

import (
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/dash"
	"github.com/itchio/mitch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Supervised launch opens the source folder. Clients can inspect the
// cartridge directly for external launch.
func Test_LaunchContentUpload(t *testing.T) {
	assert := assert.New(t)

	bi := newInstance(t)
	rc, _, cancel := bi.Unwrap()
	defer cancel()
	bi.Authenticate()

	store := bi.Server.Store()
	_developer := store.MakeUser("Paranoid Cactus")
	_game := _developer.MakeGame("UFO Swamp Odyssey")
	_game.Publish()
	_upload := _game.MakeUpload("cart")
	_upload.Type = "sourcecode"
	_upload.SetZipContentsCustom(func(ac *mitch.ArchiveContext) {
		ac.Entry("ufo.p8").String("pico-8 cartridge // http://www.pico-8.com\nversion 27\n__lua__\nfunction _draw() cls() end\n")
	})

	game := bi.FetchGame(_game.ID)
	queueRes, err := messages.InstallQueue.TestCall(rc, butlerd.InstallQueueParams{
		Game:              game,
		InstallLocationID: "tmp",
	})
	must(err)
	_, err = messages.InstallPerform.TestCall(rc, butlerd.InstallPerformParams{
		ID:            queueRes.ID,
		StagingFolder: queueRes.StagingFolder,
	})
	must(err)

	targetsRes, err := messages.LaunchGetTargets.TestCall(rc, butlerd.LaunchGetTargetsParams{
		CaveID: queueRes.CaveID,
	})
	must(err)
	require.Len(t, targetsRes.Targets, 1)
	assert.EqualValues(butlerd.LaunchStrategyShell, targetsRes.Targets[0].Strategy.Strategy)
	assert.EqualValues("Open folder", targetsRes.Targets[0].Action.Name)
	assert.EqualValues("folder-open", targetsRes.Targets[0].Action.Icon)

	inspection, err := messages.LaunchInspect.TestCall(rc, butlerd.LaunchInspectParams{CaveID: queueRes.CaveID})
	must(err)
	require.Len(t, inspection.Candidates, 1)
	assert.EqualValues("ufo.p8", inspection.Candidates[0].Path)
	assert.EqualValues(dash.FlavorPico8Cart, inspection.Candidates[0].Flavor)

	// source code with a manifest for a build that was never made: the
	// manifest fails to resolve, and the folder must still open
	_source := _developer.MakeGame("Moon Cannon source")
	_source.Publish()
	_sourceUpload := _source.MakeUpload("source")
	_sourceUpload.Type = "sourcecode"
	_sourceUpload.SetZipContentsCustom(func(ac *mitch.ArchiveContext) {
		ac.Entry("main.c").String("int main(void) { return 0; }")
		ac.Entry(".itch.toml").String(`
[[actions]]
name = "play"
path = "mooncannon{{EXT}}"
`)
	})
	sourceQueue, err := messages.InstallQueue.TestCall(rc, butlerd.InstallQueueParams{
		Game:              bi.FetchGame(_source.ID),
		InstallLocationID: "tmp",
	})
	must(err)
	_, err = messages.InstallPerform.TestCall(rc, butlerd.InstallPerformParams{
		ID:            sourceQueue.ID,
		StagingFolder: sourceQueue.StagingFolder,
	})
	must(err)
	sourceRes, err := messages.LaunchGetTargets.TestCall(rc, butlerd.LaunchGetTargetsParams{
		CaveID: sourceQueue.CaveID,
	})
	must(err)
	require.Len(t, sourceRes.Targets, 1)
	assert.EqualValues("Open folder", sourceRes.Targets[0].Action.Name)
	assert.EqualValues(butlerd.LaunchStrategyShell, sourceRes.Targets[0].Strategy.Strategy)
}
