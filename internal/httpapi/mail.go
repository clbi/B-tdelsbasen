package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/mail"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

// mailTimeout leaves time to answer before the server's write timeout.
const mailTimeout = 25 * time.Second

func (a *api) mailStatus(w http.ResponseWriter, r *http.Request, _ store.User) error {
	status, err := a.mailer.Status(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, status)
}

func (a *api) saveMail(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in mail.Input
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), mailTimeout)
	defer cancel()
	if err := a.mailer.Save(ctx, in); err != nil {
		return err
	}
	slog.InfoContext(ctx, "mail settings changed", "user", u.ID)
	return a.mailStatus(w, r, u)
}

func (a *api) testMail(w http.ResponseWriter, r *http.Request, _ store.User) error {
	ctx, cancel := context.WithTimeout(r.Context(), mailTimeout)
	defer cancel()
	if err := a.mailer.SendTest(ctx); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
