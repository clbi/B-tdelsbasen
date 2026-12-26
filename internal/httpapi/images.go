package httpapi

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"strconv"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

const maxImageSide = 2000 // pixels

// setImage takes a JPEG that the user interface has made small enough.
func (a *api) setImage(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, store.MaxImageBytes))
	if err != nil {
		return badRequest{"could not read the picture: " + err.Error()}
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%w: not a JPEG: %w", store.ErrInvalid, err)
	}
	if config.Width > maxImageSide || config.Height > maxImageSide {
		return fmt.Errorf("%w: the picture is more than %d pixels wide or high", store.ErrInvalid, maxImageSide)
	}
	if err := a.store.SetArticleImage(r.Context(), id, b); err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) deleteImage(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteArticleImage(r.Context(), id); err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) getImage(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return a.writeImage(w, r, id)
}

// writeImage leaves it to the caller to check that the picture may be seen.
func (a *api) writeImage(w http.ResponseWriter, r *http.Request, articleID int64) error {
	b, err := a.store.ArticleImage(r.Context(), articleID)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("Content-Length", strconv.Itoa(len(b)))
	h.Set("X-Content-Type-Options", "nosniff")
	// The address holds the time of the last change, so a new picture has a new address.
	// Only the browser keeps it, so that a hidden article is not left in a proxy.
	h.Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b) // can only fail if the caller has gone
	return nil
}
