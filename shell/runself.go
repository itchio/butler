package shell

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/itchio/butler/buildinfo"
	"github.com/itchio/butler/manager"
	"github.com/itchio/butler/shell/loggerwriter"
	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/eos"
	"github.com/itchio/httpkit/eos/option"
	"github.com/itchio/ox"
	"github.com/itchio/savior"
	"github.com/itchio/savior/zipextractor"
	"github.com/pkg/errors"
)

type Any map[string]interface{}

type RunSelfResult struct {
	ExitCode int
	Results  []Any
	Errors   []string
}

type OnResultFunc func(res Any)

type RunSelfParams struct {
	Consumer *state.Consumer

	// Run Butler through this compatibility layer on the target platform.
	CompatibilityLayer *manager.CompatibilityLayer

	// Required when we need to grab a non-native butler to run
	PrereqsDir string

	Args     []string
	OnResult OnResultFunc
}

type launchInfo struct {
	WorkingDir string
	SelfPath   string
}

func RunSelf(ctx context.Context, params RunSelfParams) (*RunSelfResult, error) {
	if params.CompatibilityLayer != nil && params.PrereqsDir == "" {
		return nil, errors.New("RunSelf: PrereqsDir is required to run a non-native butler")
	}

	var info launchInfo
	{
		selfPath, err := os.Executable()
		if err != nil {
			return nil, errors.Wrap(err, "getting path to own binary")
		}

		info = launchInfo{
			SelfPath:   selfPath,
			WorkingDir: "",
		}
	}

	if params.CompatibilityLayer != nil {
		switch params.CompatibilityLayer.Platform {
		case ox.PlatformWindows:
			err := fetchWindowsButler(ctx, params, &info)
			if err != nil {
				return nil, err
			}
		default:
			return nil, errors.Errorf("Don't know how to run self for platform (%s)", params.CompatibilityLayer.Platform)
		}
	}

	consumer := params.Consumer
	args := params.Args

	consumer.Infof("→ Invoking self (%s)", info.SelfPath)
	if params.CompatibilityLayer != nil {
		consumer.Infof("  through %s", params.CompatibilityLayer.Name)
	}
	consumer.Infof("  butler ::: %s", strings.Join(args, " ::: "))

	args = append([]string{"--json"}, args...)

	if params.CompatibilityLayer != nil {
		info.SelfPath, args, info.WorkingDir = params.CompatibilityLayer.Command(info.SelfPath, args)
	}

	res := &RunSelfResult{
		Results: []Any{},
	}

	cmd := exec.CommandContext(ctx, info.SelfPath, args...)
	parser, finishParsing := newParserWriter(consumer, res, params.OnResult)
	cmd.Dir = info.WorkingDir
	cmd.Stdout = parser
	cmd.Stderr = loggerwriter.New(consumer, "err")

	consumer.Debugf("Final arguments: (%s)", strings.Join(args, " ::: "))
	consumer.Debugf("Final dir: (%s)", cmd.Dir)
	consumer.Debugf("Final info was: %#v", info)

	err := cmd.Run()
	// the last lines, often the error, may still be on their way
	finishParsing()
	if len(res.Errors) > 0 {
		return nil, errors.New(res.Errors[0])
	}

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if exitError, ok := err.(*exec.ExitError); ok {
			if status, ok := exitError.Sys().(syscall.WaitStatus); ok {
				res.ExitCode = status.ExitStatus()
				return res, nil
			}
		}

		return nil, err
	}

	return res, nil
}

func fetchWindowsButler(ctx context.Context, params RunSelfParams, info *launchInfo) error {
	consumer := params.Consumer

	osarch := "windows-amd64"
	channel := osarch

	version := buildinfo.Version
	if buildinfo.Version == "head" {
		channel = osarch + "-head"
		version = buildinfo.Commit
	}

	if version == "" {
		// should only happen in development
		version = "LATEST"
	}

	butlerDir := filepath.Join(params.PrereqsDir, osarch, "butler")

	if version != "LATEST" {
		installFolder := filepath.Join(butlerDir, version)
		selfPath := filepath.Join(installFolder, "butler.exe")
		if _, err := os.Stat(selfPath); err == nil {
			consumer.Debugf("Using butler for windows from (%s)", installFolder)
			info.SelfPath = selfPath
			return nil
		}

		err := downloadWindowsButler(ctx, consumer, channel, version, installFolder)
		if err == nil {
			info.SelfPath = selfPath
			return nil
		}
		if buildinfo.Version != "head" {
			return err
		}
		// a build made from a commit that was never published
		consumer.Warnf("No butler for windows at version (%s), using the latest one: %v", version, err)
	}

	installFolder := filepath.Join(butlerDir, "LATEST")
	if err := downloadWindowsButler(ctx, consumer, channel, "LATEST", installFolder); err != nil {
		return err
	}
	info.SelfPath = filepath.Join(installFolder, "butler.exe")
	return nil
}

// downloadWindowsButler extracts a butler for windows into installFolder,
// which only exists once the whole archive is in it.
func downloadWindowsButler(ctx context.Context, consumer *state.Consumer, channel string, version string, installFolder string) error {
	consumer.Debugf("Fetching butler for windows, channel (%s), version (%s)", channel, version)
	url := fmt.Sprintf("https://broth.itch.zone/butler/%s/%s/archive/default", channel, version)

	f, err := eos.Open(ctx, url, option.WithConsumer(consumer))
	if err != nil {
		return err
	}
	defer f.Close()

	stats, err := f.Stat()
	if err != nil {
		return err
	}

	stagingFolder := installFolder + ".part"
	if err := os.RemoveAll(stagingFolder); err != nil {
		return err
	}
	defer os.RemoveAll(stagingFolder)

	sink := &savior.FolderSink{
		Directory: stagingFolder,
		Consumer:  consumer,
	}

	ze, err := zipextractor.New(f, stats.Size())
	if err != nil {
		return err
	}

	_, err = ze.Resume(nil, sink)
	if err != nil {
		return err
	}

	if err := os.RemoveAll(installFolder); err != nil {
		return err
	}
	if err := os.Rename(stagingFolder, installFolder); err != nil {
		return err
	}
	consumer.Debugf("Installed butler for windows to (%s)", installFolder)
	return nil
}

// newParserWriter returns a writer for the JSON lines of a child butler,
// and a function that ends the stream and waits until all of it has been
// handled. res must not be read before that function returns.
func newParserWriter(consumer *state.Consumer, res *RunSelfResult, onResult OnResultFunc) (io.Writer, func()) {
	pr, pw := io.Pipe()
	done := make(chan struct{})

	go func() {
		defer close(done)

		// not a bufio.Scanner: it gives up on long lines, and everything
		// after one would be lost
		r := bufio.NewReader(pr)
		for {
			line, readErr := r.ReadBytes('\n')
			if readErr != nil && len(line) == 0 {
				break
			}
			data := bytes.TrimRight(line, "\r\n")

			obj := make(Any)
			err := json.Unmarshal(data, &obj)
			if err == nil {
				switch obj["type"] {
				case "log":
					if consumer.OnMessage != nil {
						if level, ok := obj["level"].(string); ok {
							if message, ok := obj["message"].(string); ok {
								consumer.OnMessage(level, message)
							}
						}
					}
				case "progress":
					if progress, ok := obj["progress"].(float64); ok {
						consumer.Progress(progress)
					}
				case "result":
					if value, ok := obj["value"].(map[string]interface{}); ok {
						if onResult != nil {
							onResult(value)
						} else {
							res.Results = append(res.Results, value)
						}
					} else {
						consumer.Warnf("runself: ignoring result because value is not a map")
					}
				case "error":
					if message, ok := obj["message"].(string); ok {
						res.Errors = append(res.Errors, message)
					}
				}
			} else {
				consumer.Infof("self: %s", string(data))
			}
		}
	}()

	finish := func() {
		pw.Close()
		<-done
	}
	return pw, finish
}
