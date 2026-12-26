package httpapi_test

import (
	"archive/zip"
	"bytes"
	"io"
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
