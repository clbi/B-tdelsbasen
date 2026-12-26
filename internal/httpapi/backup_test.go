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
	req, _ := http.NewRequest("GET", c.url+"/api/backup", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		t.Fatal(res.Status, err)
	}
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
