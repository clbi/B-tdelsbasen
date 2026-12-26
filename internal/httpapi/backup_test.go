package httpapi_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"testing"
)

func TestBackup(t *testing.T) {
	c := newClient(t)
	c.article("IMP-501", "Impeller")
	b := c.download("/api/backup")
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := archive.Open("articles.csv")
	if err != nil {
		t.Fatal(err)
	}
	if articles, err := io.ReadAll(file); err != nil || !bytes.Contains(articles, []byte("IMP-501")) {
		t.Fatalf("got %q, %v", articles, err)
	}
	c.token = "guess"
	c.fails("GET", "/api/backup", nil, 401, "not_logged_in")
}

func TestRestore(t *testing.T) {
	c := newClient(t)
	a := c.article("IMP-501", "Impeller")
	var backup bytes.Buffer
	if err := c.store.Backup(t.Context(), &backup); err != nil {
		t.Fatal(err)
	}
	c.article("NEW", "Tillagd efteråt")
	restore := func(body []byte) int {
		req, _ := http.NewRequest("POST", c.url+"/api/restore", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := restore([]byte("semester.jpg")); got != 422 {
		t.Fatalf("got %d", got)
	}
	if got := restore(backup.Bytes()); got != 204 {
		t.Fatalf("got %d", got)
	}
	var found []article
	c.do("GET", "/api/articles", nil, 200, &found) // still logged in
	if len(found) != 1 || found[0].ID != a.ID {
		t.Fatalf("got %v", found)
	}
	c.token = "guess"
	if got := restore(backup.Bytes()); got != 401 {
		t.Fatalf("got %d", got)
	}
}
