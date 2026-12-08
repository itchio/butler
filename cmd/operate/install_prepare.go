package operate

import (
	"io"
	"time"

	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/headway/united"
	"github.com/itchio/httpkit/eos"
	"github.com/itchio/httpkit/eos/option"
	"github.com/itchio/hush"
	"github.com/itchio/hush/bfs"
	"github.com/pkg/errors"
)

type InstallPerformStrategy = int

const (
	InstallPerformStrategyNone    InstallPerformStrategy = 0
	InstallPerformStrategyInstall InstallPerformStrategy = 1
	InstallPerformStrategyHeal    InstallPerformStrategy = 2
	InstallPerformStrategyUpgrade InstallPerformStrategy = 3
)

type InstallPrepareResult struct {
	File      eos.File
	ReceiptIn *bfs.Receipt
	Strategy  InstallPerformStrategy
}

type InstallTask func(res *InstallPrepareResult) error

func InstallPrepare(oc *OperationContext, meta *MetaSubcontext, isub *InstallSubcontext, allowDownloads bool, task InstallTask) error {
	rc := oc.rc
	params := meta.Data
	consumer := oc.Consumer()

	client := rc.Client(params.Access.APIKey)

	res := &InstallPrepareResult{}

	receiptIn, err := bfs.ReadReceipt(params.InstallFolder)
	if err != nil {
		receiptIn = nil
		consumer.Errorf("Could not read existing receipt: %s", err.Error())
	}

	if receiptIn == nil {
		consumer.Infof("No receipt found.")
	}

	res.ReceiptIn = receiptIn

	istate := isub.Data

	if istate.DownloadSessionID == "" {
		res, err := client.NewDownloadSession(rc.Ctx, itchio.NewDownloadSessionParams{
			GameID:      params.Game.ID,
			Credentials: params.Access.Credentials,
		})
		if err != nil {
			return errors.WithStack(err)
		}
		istate.DownloadSessionID = res.UUID
		err = oc.Save(isub)
		if err != nil {
			return err
		}

		consumer.Infof("→ Starting fresh download session (%s)", istate.DownloadSessionID)
	} else {
		consumer.Infof("↻ Resuming download session (%s)", istate.DownloadSessionID)
	}

	if receiptIn == nil {
		consumer.Infof("← No previous install info (no recorded upload or build)")
	} else {
		consumer.Infof("← Previously installed:")
		LogUpload(consumer, receiptIn.Upload, receiptIn.Build)
	}

	consumer.Infof("→ To be installed:")
	LogUpload(consumer, params.Upload, params.Build)

	if receiptIn != nil && receiptIn.Upload != nil && receiptIn.Upload.ID == params.Upload.ID {
		consumer.Infof("Installing over same upload")
		if receiptIn.Build != nil && params.Build != nil {
			oldID := receiptIn.Build.ID
			newID := params.Build.ID
			if newID > oldID {
				consumer.Infof("↑ Upgrading from build %d to %d", oldID, newID)
				if istate.UsingHealFallback {
					consumer.Infof("Using heal fallback (as specified in install state)")
					res.Strategy = InstallPerformStrategyHeal
					return task(res)
				}

				upgradeRes, err := client.GetBuildUpgradePath(rc.Ctx, itchio.GetBuildUpgradePathParams{
					CurrentBuildID: oldID,
					TargetBuildID:  newID,
					Credentials:    params.Access.Credentials,
				})
				if err != nil {
					consumer.Warnf("Could not find upgrade path: %s", err.Error())
					consumer.Infof("Falling back to heal...")
					res.Strategy = InstallPerformStrategyHeal
					return task(res)
				}

				upgradePath := upgradeRes.UpgradePath
				// skip the current build, we're not interested in it
				upgradePath.Builds = upgradePath.Builds[1:]

				var totalUpgradeSize int64
				consumer.Infof("Found upgrade path with %d items: ", len(upgradePath.Builds))

				for _, b := range upgradePath.Builds {
					f := FindBuildFile(b.Files, itchio.BuildFileTypePatch, itchio.BuildFileSubTypeDefault)
					if f == nil {
						consumer.Warnf("Whoops, build %d is missing a patch, falling back to heal...", b.ID)
						res.Strategy = InstallPerformStrategyHeal
						return task(res)
					}

					{
						of := FindBuildFile(b.Files, itchio.BuildFileTypePatch, itchio.BuildFileSubTypeOptimized)
						if of != nil {
							f = of
						}
					}

					consumer.Infof(" - Build %d (%s)", b.ID, united.FormatBytes(f.Size))
					totalUpgradeSize += f.Size
				}
				fullUploadSize := params.Upload.Size

				var comparative = "smaller than"
				if totalUpgradeSize > fullUploadSize {
					comparative = "larger than"
				}
				consumer.Infof("Total upgrade size %s is %s full upload %s",
					united.FormatBytes(totalUpgradeSize),
					comparative,
					united.FormatBytes(fullUploadSize),
				)

				if totalUpgradeSize > fullUploadSize {
					consumer.Infof("Heal is less expensive, let's do that")
					res.Strategy = InstallPerformStrategyHeal
					return task(res)
				}

				consumer.Infof("Will apply %d patches", len(upgradePath.Builds))
				res.Strategy = InstallPerformStrategyUpgrade

				if istate.UpgradePath == nil {
					istate.UpgradePath = upgradePath
					istate.UpgradePathIndex = 0
					err = oc.Save(isub)
					if err != nil {
						return err
					}
				} else {
					consumer.Infof("%d patches already done, letting it resume", istate.UpgradePathIndex)
				}

				return task(res)
			} else if newID < oldID {
				consumer.Infof("↓ Downgrading from build %d to %d", oldID, newID)
				res.Strategy = InstallPerformStrategyHeal
				return task(res)
			}

			consumer.Infof("↺ Re-installing build %d", newID)
			res.Strategy = InstallPerformStrategyHeal
			return task(res)
		}
	}

	installSourceFileType := ""
	if params.IgnoreInstallers {
		installSourceFileType = "archive"
	}
	installSourceURL := MakeSourceURL(client, consumer, istate.DownloadSessionID, params, installSourceFileType)

	beforeOpen := time.Now()
	file, err := eos.Open(oc.Ctx(), installSourceURL, option.WithConsumer(consumer))
	consumer.Infof("(opening file took %s)", time.Since(beforeOpen))
	if err != nil {
		if params.Upload.Storage == itchio.UploadStorageExternal {
			err = ExternalOpenError(consumer, params.Upload.Host, err)
		}
		return errors.WithStack(err)
	}
	res.File = file
	defer file.Close()

	if params.Upload.Storage == itchio.UploadStorageExternal {
		consumer.Infof("Dealing with an external upload (from %s)", params.Upload.Host)

		if !istate.IsAvailableLocally {
			err := CheckExternalSource(consumer, params.Upload.Host, file)
			if err != nil {
				return err
			}
		}

		if !allowDownloads {
			consumer.Warnf("Can't determine source information at that time")
			return nil
		}

		consumer.Warnf("Forcing download before we check anything else.")
		lf, err := doForceLocal(file, oc, meta, isub)
		if err != nil {
			return errors.WithStack(err)
		}

		file.Close()
		file = lf
		res.File = lf
	}

	if istate.InstallerInfo == nil || istate.InstallerInfo.Type == hush.InstallerTypeUnknown {
		consumer.Infof("Determining source information...")

		installerInfo, err := hush.GetInstallerInfoWithParams(hush.GetInstallerInfoParams{
			Consumer:                consumer,
			File:                    file,
			NormalizeZipBackslashes: true,
		})
		if err != nil {
			return errors.WithStack(err)
		}

		// sniffing may have read parts of the file, so seek back to beginning
		_, err = file.Seek(0, io.SeekStart)
		if err != nil {
			return errors.WithStack(err)
		}

		if params.IgnoreInstallers {
			switch installerInfo.Type {
			case hush.InstallerTypeArchive:
				// that's cool
			case hush.InstallerTypeNaked:
				// that's cool too
			default:
				consumer.Infof("Asked to ignore installers, forcing (naked) instead of (%s)", installerInfo.Type)
				installerInfo.Type = hush.InstallerTypeNaked
			}
		}

		dui, err := AssessDiskUsage(file, receiptIn, params.InstallFolder, installerInfo)
		if err != nil {
			return errors.WithMessage(err, "assessing disk usage")
		}

		consumer.Infof("Estimated disk usage (accuracy: %s)", dui.Accuracy)
		consumer.Infof("  ✓ %s needed free space", united.FormatBytes(dui.NeededFreeSpace))
		consumer.Infof("  ✓ %s final disk usage", united.FormatBytes(dui.FinalDiskUsage))

		istate.InstallerInfo = installerInfo
		err = oc.Save(isub)
		if err != nil {
			return err
		}
	} else {
		consumer.Infof("Using cached source information")
	}

	return task(res)
}
