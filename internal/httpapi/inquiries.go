package httpapi

import (
	"net/http"
	"strings"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// createInquiry takes a question from a customer.
func (a *api) createInquiry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		store.InquiryInput
		// Hidden in the form, so only programs that fill in everything send it.
		Website string `json:"website"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Website == "" {
		if err := a.store.CreateInquiry(r.Context(), id, in.InquiryInput); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) listInquiries(w http.ResponseWriter, r *http.Request, _ store.User) error {
	limit, offset, err := page(r)
	if err != nil {
		return err
	}
	inquiries, err := a.store.Inquiries(r.Context(), limit, offset)
	if err != nil {
		return err
	}
	for i := range inquiries {
		inquiries[i].ReplyDraft = strings.ReplaceAll(inquiries[i].ReplyDraft, store.NamePlaceholder, inquiries[i].Name)
	}
	return writeJSON(w, http.StatusOK, inquiries)
}

func (a *api) countNewInquiries(w http.ResponseWriter, r *http.Request, _ store.User) error {
	n, err := a.store.CountNewInquiries(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]int{"new": n})
}

func (a *api) setInquiryStatus(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetInquiryStatus(r.Context(), id, in.Status); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) deleteInquiry(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteInquiry(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
