package desktop

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archive(t *testing.T) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, err := z.Create("articles.csv")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte(strings.Repeat("IMP-501\n", 100)))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBackupToDrive(t *testing.T) {
	good := archive(t)
	damaged := bytes.Clone(good)
	damaged[45] ^= 0xff
	for name, test := range map[string]struct {
		status  int
		content []byte
		free    uint64
		missing bool
		want    string // error code
	}{
		"saved":      {status: 200, content: good, free: 1 << 20},
		"logged out": {status: 401, free: 1 << 20, want: "not_logged_in"},
		"old server": {status: 404, free: 1 << 20, want: "backup_failed"},
		"damaged":    {status: 200, content: damaged, free: 1 << 20, want: "backup_failed"},
		"cut short":  {status: 200, content: good[:len(good)/2], free: 1 << 20, want: "backup_failed"},
		"full":       {status: 200, content: good, free: 10, want: "drive_full"},
		"unplugged":  {status: 200, content: good, missing: true, want: "drive_missing"},
	} {
		t.Run(name, func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/backup" || r.Header.Get("Authorization") != "Bearer secret" {
					t.Errorf("got %s %v", r.URL, r.Header)
				}
				w.WriteHeader(test.status)
				w.Write(test.content)
			}))
			defer api.Close()
			usb := t.TempDir()
			a := newApp(t, &memory{server: api.URL, token: "secret"}, nil)
			a.drives = func() ([]Drive, error) {
				if test.missing {
					return nil, nil
				}
				return []Drive{{Path: usb, Free: test.free}}, nil
			}
			body, _ := json.Marshal(map[string]string{"path": usb})
			w := do(a, "POST", "/client/backup", string(body))
			var out struct{ Code, File string }
			json.NewDecoder(w.Body).Decode(&out)
			files, err := os.ReadDir(usb)
			if err != nil {
				t.Fatal(err)
			}
			if test.want != "" {
				if out.Code != test.want || len(files) != 0 {
					t.Fatalf("got %d %q and files %v, want %q", w.Code, out.Code, files, test.want)
				}
				return
			}
			saved, err := os.ReadFile(filepath.Join(usb, out.File))
			if w.Code != 200 || err != nil || !bytes.Equal(saved, good) || len(files) != 1 {
				t.Fatalf("got %d %+v, %v, files %v", w.Code, out, err, files)
			}
		})
	}
}

func TestBackupIsNotSavedOutsideADrive(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(archive(t)) }))
	defer api.Close()
	dir := t.TempDir()
	a := newApp(t, &memory{server: api.URL, token: "secret"}, nil)
	body, _ := json.Marshal(map[string]string{"path": dir})
	if w := do(a, "POST", "/client/backup", string(body)); w.Code != 409 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("saved %v", files)
	}
}

func TestBackupsInTheSameSecondAreBothKept(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(archive(t)) }))
	defer api.Close()
	usb := t.TempDir()
	a := newApp(t, &memory{server: api.URL, token: "secret"}, nil)
	a.drives = func() ([]Drive, error) { return []Drive{{Path: usb, Free: 1 << 20}}, nil }
	for want := 1; want <= 3; want++ {
		if _, err := a.saveBackup(t.Context(), usb); err != nil {
			t.Fatal(err)
		}
		if got := len(backupsOn(usb)); got != want {
			t.Fatalf("%d backups on the drive, want %d", got, want)
		}
	}
}
