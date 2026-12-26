package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticBackup(t *testing.T) {
	content := archive(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(content) }))
	defer api.Close()
	const old = "Batdelsbasen 2020-01-02 10.00.00.zip"
	used, unrelated := t.TempDir(), t.TempDir()
	put(t, used, old)
	put(t, used, old+".part")
	put(t, unrelated, "semester.jpg")
	m := &memory{server: api.URL}
	a := newApp(t, m, nil)
	a.drives = func() ([]Drive, error) {
		return []Drive{{Path: used, Free: 1 << 20}, {Path: unrelated, Free: 1 << 20}}, nil
	}
	files := func(dir string) int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}

	if err := a.backupDueDrives(t.Context()); err != nil || files(used) != 2 {
		t.Fatalf("logged out: %v, %d files", err, files(used))
	}
	a.token = "secret"
	for range 2 { // the second time there is one from today
		if err := a.backupDueDrives(t.Context()); err != nil {
			t.Fatal(err)
		}
		if files(used) != 2 || files(unrelated) != 1 {
			t.Fatalf("got %d and %d files", files(used), files(unrelated))
		}
	}
	if _, err := os.Stat(filepath.Join(used, old)); err != nil {
		t.Fatal("the old backup is gone")
	}
	if time.Since(m.lastBackup) > time.Minute {
		t.Fatalf("last backup %v", m.lastBackup)
	}
}

func TestFailedAutomaticBackupIsShownUntilOneSucceeds(t *testing.T) {
	content := archive(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(content) }))
	defer api.Close()
	usb := t.TempDir()
	put(t, usb, "Batdelsbasen 2020-01-02 10.00.00.zip")
	a := newApp(t, &memory{server: api.URL, token: "secret"}, nil)
	free := uint64(1)
	a.drives = func() ([]Drive, error) { return []Drive{{Path: usb, Free: free}}, nil }
	status := func() string { return do(a, "GET", "/client/backup", "").Body.String() }

	if err := a.backupDueDrives(t.Context()); err == nil || !strings.Contains(status(), `"drive_full"`) {
		t.Fatalf("got %v, %s", err, status())
	}
	free = 1 << 20
	if err := a.backupDueDrives(t.Context()); err != nil || strings.Contains(status(), "failure") {
		t.Fatalf("got %v, %s", err, status())
	}
}

func TestDue(t *testing.T) {
	day := func(s string) time.Time {
		d, err := time.ParseInLocation(time.DateTime, s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	now := day("2026-12-26 00:01:00")
	for name, test := range map[string]struct {
		backups []time.Time
		want    bool
	}{
		"never used":       {nil, false},
		"yesterday":        {[]time.Time{day("2026-12-25 23:59:00")}, true},
		"today":            {[]time.Time{day("2026-12-25 10:00:00"), day("2026-12-26 00:00:30")}, false},
		"wrong clock once": {[]time.Time{day("2031-01-01 10:00:00"), day("2026-12-26 00:00:30")}, false},
	} {
		if got := due(test.backups, now); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
