// Package update keeps the installed client up to date with the releases on
// GitHub. When the program starts, the user interface waits for the first look
// for a new version and restarts into it. A version that is found later takes
// the running program's place when the program closes, or if the person asks.
package update

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	repository = "clbi/B-tdelsbasen"
	// What .github/workflows/client.yml names the files in a release.
	programAsset  = "Batdelsbasen.exe"
	checksumAsset = "SHA256SUMS"

	// Set for the program that Restart opens. That program does not make
	// anyone wait for an update again, even if this one could not be installed.
	restartedEnv = "BATDELSBASEN_RESTARTED"
)

// What the first look for a new version is doing.
const (
	Checking    = "checking"
	Downloading = "downloading"
)

type Updates struct {
	updater *updater.Updater
	program string // path of the running program

	mu         sync.Mutex
	ready      string // version that is downloaded and checked
	starting   string // Checking, Downloading, or empty when the first look is over
	restarting bool
}

// New takes Wails' updater, which has not been configured, and the version
// that is running. baseURL replaces GitHub's API in tests.
func New(u *updater.Updater, version, baseURL string) (*Updates, error) {
	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	releases, err := github.New(github.Config{
		Repository:    repository,
		BaseURL:       baseURL,
		ChecksumAsset: checksumAsset,
		AssetMatcher:  match,
		// Covers the whole download, which can be slow.
		HTTPClient: &http.Client{Timeout: 15 * time.Minute},
	})
	if err != nil {
		return nil, err
	}
	err = u.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{releases},
		Window:         updater.WindowNone,
	})
	if err != nil {
		return nil, err
	}
	starting := Checking
	if os.Getenv(restartedEnv) != "" {
		starting = ""
		os.Unsetenv(restartedEnv)
	}
	return &Updates{updater: u, program: program, starting: starting}, nil
}

func match(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
	for i, a := range assets {
		if a.Name == programAsset {
			return i
		}
	}
	return -1
}

// Run looks for a new version at every interval, until one has been downloaded
// or ctx is done. Call it only when no other copy of the program is running,
// since it removes what earlier updates left behind.
func (u *Updates) Run(ctx context.Context, interval time.Duration) {
	u.removeLeftovers()
	for {
		ready, err := u.download(ctx)
		if err != nil {
			slog.Warn("could not update", "error", err)
		}
		u.mu.Lock()
		u.starting = ""
		u.mu.Unlock()
		if ready {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (u *Updates) download(ctx context.Context) (ready bool, err error) {
	release, err := u.updater.Check(ctx)
	if err != nil || release == nil {
		return false, err
	}
	if release.Verification == nil {
		return false, fmt.Errorf("release %s has no checksum for the program", release.Version)
	}
	u.mu.Lock()
	if u.starting != "" {
		u.starting = Downloading
	}
	u.mu.Unlock()
	if err := u.updater.DownloadAndInstall(ctx); err != nil {
		return false, err
	}
	u.mu.Lock()
	u.ready = release.Version
	u.mu.Unlock()
	return true, nil
}

// Status returns the version that waits to be installed, if any, and what the
// first look for a new version is doing: Checking, Downloading, or nothing
// when it is over.
func (u *Updates) Status() (ready, starting string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.ready, u.starting
}

// Restart closes the program and opens the new version.
func (u *Updates) Restart(ctx context.Context) error {
	u.mu.Lock()
	if u.restarting {
		u.mu.Unlock()
		return nil
	}
	u.restarting = true
	u.mu.Unlock()
	// Wails starts a helper that waits for this program to close. The helper
	// and the program that it opens get this program's environment.
	os.Setenv(restartedEnv, "1")
	err := u.updater.Restart(ctx)
	if err != nil {
		u.mu.Lock()
		u.restarting = false
		u.mu.Unlock()
	}
	return err
}

// Close installs a version that is ready, so that it opens the next time.
// Call it when the program closes.
func (u *Updates) Close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ready == "" || u.restarting {
		return
	}
	if err := replace(u.program, u.updater.DownloadedPath()); err != nil {
		slog.Error("could not install the new version", "error", err)
	}
}

// replace puts the file next in program's place. Windows lets a running
// program be renamed but not deleted, so the old one is left for later.
func replace(program, next string) error {
	old := oldName(program)
	if err := os.Rename(program, old); err != nil {
		return err
	}
	if err := os.Rename(next, program); err != nil {
		if undo := os.Rename(old, program); undo != nil {
			return fmt.Errorf("%w, and could not restore the old version: %w", err, undo)
		}
		return err
	}
	return nil
}

func oldName(program string) string { return program + ".old" }

func (u *Updates) removeLeftovers() {
	// Downloads that were never installed, in folders named by Wails.
	downloads, _ := filepath.Glob(filepath.Join(filepath.Dir(u.program), "wails-update-*"))
	// Wails adds a number to the name when it is Wails that installs.
	old, _ := filepath.Glob(oldName(u.program) + "*")
	for _, path := range append(downloads, old...) {
		if err := os.RemoveAll(path); err != nil {
			slog.Warn("could not remove what an update left behind", "error", err)
		}
	}
}
