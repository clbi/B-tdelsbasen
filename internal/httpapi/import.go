package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/excel"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

const maxWorkbookUpload = 10 << 20

// allowSlow gives a big upload longer than the server gives other requests.
func allowSlow(w http.ResponseWriter) error {
	deadline := time.Now().Add(10 * time.Minute)
	c := http.NewResponseController(w)
	return errors.Join(c.SetReadDeadline(deadline), c.SetWriteDeadline(deadline))
}

func readWorkbook(w http.ResponseWriter, r *http.Request) (excel.File, error) {
	if err := allowSlow(w); err != nil {
		return excel.File{}, err
	}
	body := http.MaxBytesReader(w, r.Body, maxWorkbookUpload)
	file, err := excel.Read(body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return excel.File{}, excel.ErrTooManyRows
	}
	return file, err
}

// previewImport says what startImport would do with the workbook in the body.
func (a *api) previewImport(w http.ResponseWriter, r *http.Request, _ store.User) error {
	file, err := readWorkbook(w, r)
	if err != nil {
		return err
	}
	plan, err := a.store.PlanImport(r.Context(), file.Articles)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		store.ImportPlan
		Skipped []excel.Remark `json:"skipped"`
		Notes   []excel.Remark `json:"notes"`
	}{plan, file.Skipped, file.Notes})
}

// startImport takes the same workbook as previewImport and the fingerprint of its answer.
func (a *api) startImport(w http.ResponseWriter, r *http.Request, u store.User) error {
	file, err := readWorkbook(w, r)
	if err != nil {
		return err
	}
	update := r.URL.Query().Get("update") == "true"
	plan, err := a.store.Import(r.Context(), u.ID, file.Articles, update, r.URL.Query().Get("fingerprint"))
	if err != nil {
		return err
	}
	changed := 0
	if update {
		changed = len(plan.Changed)
	}
	slog.InfoContext(r.Context(), "workbook imported", "user", u.Username, "new", len(plan.New), "changed", changed)
	return writeJSON(w, http.StatusOK, map[string]int{"created": len(plan.New), "changed": changed})
}
