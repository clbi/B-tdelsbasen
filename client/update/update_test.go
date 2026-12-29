package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type host struct{}

func (host) Emit(string, ...any) bool                              { return false }
func (host) OnEvent(string, func(any)) func()                      { return func() {} }
func (host) OpenWindow(updater.WindowOptions) updater.WindowHandle { panic("opened a window") }
func (host) Quit()                                                 {}

// newUpdates runs version 1.2.9 against a GitHub that has the given release.
func newUpdates(t *testing.T, tag, checksums string) *Updates {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	asset := func(name, content string) string {
		mux.HandleFunc("/"+name, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, content) })
		return fmt.Sprintf(`{"name":%q,"size":%d,"url":%q}`, name, len(content), srv.URL+"/"+name)
	}
	assets := asset("Batdelsbasen-installation.exe", "installer") + "," + asset(programAsset, "new program")
	if checksums != "" {
		assets += "," + asset(checksumAsset, checksums)
	}
	mux.HandleFunc("/repos/"+repository+"/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"tag_name":%q,"assets":[%s]}`, tag, assets)
	})
	u, err := New(updater.New(host{}), "1.2.9", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Wails downloads to the folder of the test program, which stays as it is.
	u.program = filepath.Join(t.TempDir(), programAsset)
	if err := os.WriteFile(u.program, []byte("old program"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if path := u.updater.DownloadedPath(); path != "" {
			os.RemoveAll(filepath.Dir(path))
		}
	})
	return u
}

func checksum(content string) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), programAsset)
}

func (u *Updates) installed(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(u.program)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestNewVersionIsInstalledWhenTheProgramCloses(t *testing.T) {
	u := newUpdates(t, "v1.2.10", checksum("new program"))
	u.Run(t.Context(), time.Hour)
	if u.ready != "1.2.10" || u.installed(t) != "old program" {
		t.Fatalf("ready %q, installed %q", u.ready, u.installed(t))
	}
	u.Close()
	if got := u.installed(t); got != "new program" {
		t.Fatalf("installed %q", got)
	}
	u.removeLeftovers()
	if files, _ := os.ReadDir(filepath.Dir(u.program)); len(files) != 1 {
		t.Fatalf("left behind %v", files)
	}
}

func TestReleasesThatAreNotInstalled(t *testing.T) {
	for name, c := range map[string]struct {
		tag, checksums string
		wantErr        bool
	}{
		"same version":  {"v1.2.9", checksum("new program"), false},
		"older version": {"v1.2.8", checksum("new program"), false},
		"damaged":       {"v1.2.10", checksum("something else"), true},
		"no checksum":   {"v1.2.10", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpdates(t, c.tag, c.checksums)
			ready, err := u.download(t.Context())
			if ready || (err != nil) != c.wantErr {
				t.Fatalf("got %v, %v", ready, err)
			}
			u.Close()
			if u.ready != "" || u.installed(t) != "old program" {
				t.Fatalf("ready %q, installed %q", u.ready, u.installed(t))
			}
		})
	}
}

func TestOldVersionIsKeptIfTheNewOneIsGone(t *testing.T) {
	u := newUpdates(t, "v1.2.10", checksum("new program"))
	u.Run(context.Background(), time.Hour)
	os.Remove(u.updater.DownloadedPath())
	u.Close()
	if got := u.installed(t); got != "old program" {
		t.Fatalf("installed %q", got)
	}
}

func TestOnlyTheFirstLookKeepsThePersonWaiting(t *testing.T) {
	u := newUpdates(t, "v1.2.10", checksum("new program"))
	if _, starting := u.Status(); starting != Checking {
		t.Fatalf("before: %q", starting)
	}
	u.Run(t.Context(), time.Hour)
	if ready, starting := u.Status(); ready != "1.2.10" || starting != "" {
		t.Fatalf("after: %q, %q", ready, starting)
	}

	// Otherwise a version that can't be installed would restart the program for ever.
	t.Setenv(restartedEnv, "1")
	u = newUpdates(t, "v1.2.10", checksum("new program"))
	if _, starting := u.Status(); starting != "" {
		t.Fatalf("after a restart: %q", starting)
	}
	if os.Getenv(restartedEnv) != "" {
		t.Fatal("programs that this one opens would also count as restarted")
	}
}

func TestNobodyWaitsWhenGitHubCannotBeReached(t *testing.T) {
	u, err := New(updater.New(host{}), "1.2.9", "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	u.program = filepath.Join(t.TempDir(), programAsset)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	u.Run(ctx, time.Hour)
	if ready, starting := u.Status(); ready != "" || starting != "" {
		t.Fatalf("got %q, %q", ready, starting)
	}
}
