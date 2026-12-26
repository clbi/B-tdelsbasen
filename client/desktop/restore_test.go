package desktop

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreFromDrive(t *testing.T) {
	const file = "Batdelsbasen 2020-01-02 10.00.00.zip"
	old, now := archive(t), archive(t)
	for name, test := range map[string]struct {
		file    string
		content []byte
		free    uint64
		answer  int
		body    string
		want    string // error code
		sent    bool
	}{
		"restored":        {file: file, content: old, free: 1 << 20, answer: 204, sent: true},
		"refused":         {file: file, content: old, free: 1 << 20, answer: 422, body: `{"code":"newer_backup"}`, want: "newer_backup", sent: true},
		"old server":      {file: file, content: old, free: 1 << 20, answer: 404, want: "restore_failed", sent: true},
		"no answer":       {file: file, content: old, free: 1 << 20, answer: 504, want: "restore_unknown", sent: true},
		"damaged":         {file: file, content: old[:50], free: 1 << 20, want: "bad_backup"},
		"gone":            {file: strings.Replace(file, "2020", "2021", 1), content: old, free: 1 << 20, want: "backup_unreadable"},
		"other file":      {file: "../" + file, content: old, free: 1 << 20, want: "bad_request"},
		"no room to undo": {file: file, content: old, free: 1, want: "drive_full"},
	} {
		t.Run(name, func(t *testing.T) {
			usb := t.TempDir()
			sent := false
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					w.Write(now)
					return
				}
				sent = true
				got, _ := io.ReadAll(r.Body)
				if r.URL.Path != "/api/restore" || r.Header.Get("Authorization") != "Bearer secret" || !bytes.Equal(got, old) {
					t.Errorf("got %s with %d bytes", r.URL, len(got))
				}
				if n := len(backupsOn(usb)); n != 2 {
					t.Errorf("%d backups on the drive before the restore, want 2", n)
				}
				w.WriteHeader(test.answer)
				io.WriteString(w, test.body)
			}))
			defer api.Close()
			if err := os.WriteFile(filepath.Join(usb, file), test.content, 0o600); err != nil {
				t.Fatal(err)
			}
			a := newApp(t, &memory{server: api.URL, token: "secret"}, nil)
			a.drives = func() ([]Drive, error) { return []Drive{{Path: usb, Free: test.free}}, nil }
			body, _ := json.Marshal(map[string]string{"path": usb, "file": test.file})
			w := do(a, "POST", "/client/restore", string(body))
			var out struct {
				Code string
				Undo string `json:"undo_file"`
			}
			json.NewDecoder(w.Body).Decode(&out)
			if out.Code != test.want || sent != test.sent {
				t.Fatalf("got %d %+v, sent %v", w.Code, out, sent)
			}
			if test.want == "" {
				if _, err := os.Stat(filepath.Join(usb, out.Undo)); err != nil || out.Undo == "" {
					t.Fatalf("no way back: %v", err)
				}
			}
		})
	}
}

func TestListBackups(t *testing.T) {
	usb := t.TempDir()
	for _, name := range []string{"Batdelsbasen 2025-01-02 10.00.00.zip", "Batdelsbasen 2026-01-02 10.00.00.zip", "semester.jpg"} {
		put(t, usb, name)
	}
	a := newApp(t, &memory{}, nil)
	a.drives = func() ([]Drive, error) { return []Drive{{Path: usb}}, nil }
	var got []savedBackup
	json.NewDecoder(do(a, "GET", "/client/backups?path="+usb, "").Body).Decode(&got)
	if len(got) != 2 || got[0].File != "Batdelsbasen 2026-01-02 10.00.00.zip" {
		t.Fatalf("got %v", got)
	}
	if w := do(a, "GET", "/client/backups?path=/etc", ""); w.Code != 409 {
		t.Fatalf("got %d", w.Code)
	}
}
