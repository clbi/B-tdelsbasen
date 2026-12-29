package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/excel"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

func (a *api) export(w http.ResponseWriter, r *http.Request, u store.User) error {
	articles, stock, parts, err := a.store.Register(r.Context())
	if err != nil {
		return err
	}
	// Complete before anything is sent, so that a failure is never taken for a workbook.
	var b bytes.Buffer
	if err := excel.Write(&b, articles, stock, parts); err != nil {
		return err
	}
	slog.InfoContext(r.Context(), "register exported", "user", u.Username, "articles", len(articles))
	return writeFile(w, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", &b)
}
