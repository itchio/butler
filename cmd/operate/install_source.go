package operate

import (
	"context"

	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/eos"
	"github.com/itchio/httpkit/eos/option"
	"github.com/itchio/wharf/pwr"
)

// OpenInstallSource opens what installing params downloads: the build's
// file of type fileType ("archive" when empty) if there's a build,
// otherwise the upload itself. sessionID groups the downloads of one
// install for the server's download counts. ctx governs the file's life.
func OpenInstallSource(ctx context.Context, client *itchio.Client, sessionID string, params *InstallParams, fileType string, opts ...option.Option) (eos.File, error) {
	return openInstallSource(ctx, client, sessionID, params, fileType, false, opts...)
}

// OpenProbeInstallSource is OpenInstallSource for a file that's only
// inspected, not installed: the server doesn't count it as a download.
func OpenProbeInstallSource(ctx context.Context, client *itchio.Client, sessionID string, params *InstallParams, fileType string, opts ...option.Option) (eos.File, error) {
	return openInstallSource(ctx, client, sessionID, params, fileType, true, opts...)
}

func openInstallSource(ctx context.Context, client *itchio.Client, sessionID string, params *InstallParams, fileType string, probe bool, opts ...option.Option) (eos.File, error) {
	if build := params.Build; build != nil {
		if fileType == "" {
			fileType = "archive"
		}

		return client.OpenBuildDownload(ctx, itchio.BuildDownloadParams{
			BuildID:     build.ID,
			UUID:        sessionID,
			Credentials: params.Access.Credentials,
			Type:        itchio.BuildFileType(fileType),
			Probe:       probe,
		}, opts...)
	}

	return client.OpenUploadDownload(ctx, itchio.UploadDownloadParams{
		UploadID:    params.Upload.ID,
		UUID:        sessionID,
		Credentials: params.Access.Credentials,
		Probe:       probe,
	}, opts...)
}

// HealArchiveOpener returns an opener for the build archive to heal from,
// as pwr.ValidatorContext.HealArchive expects.
func HealArchiveOpener(client *itchio.Client, sessionID string, params *InstallParams) pwr.ArchiveOpener {
	return func(ctx context.Context, consumer *state.Consumer) (eos.File, error) {
		return OpenInstallSource(ctx, client, sessionID, params, "archive", option.WithConsumer(consumer))
	}
}
