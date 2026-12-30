package project

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Amar788kar/deployhub/backend/internal/httpx"
)

// Handler serves the /projects routes.
type Handler struct {
	store        Store
	beforeDelete func(ctx context.Context, id int64) error
	extra        []func(chi.Router)
}

// NewHandler returns a Handler using store.
func NewHandler(store Store) *Handler { return &Handler{store: store} }

// BeforeDelete registers a hook run before a project is deleted, for example
// to stop its containers. An error wrapping ErrConflict gives a 409.
func (h *Handler) BeforeDelete(fn func(ctx context.Context, id int64) error) *Handler {
	h.beforeDelete = fn
	return h
}

// With registers extra routes on the projects router.
func (h *Handler) With(fn func(chi.Router)) *Handler {
	h.extra = append(h.extra, fn)
	return h
}

// Routes mounts the CRUD routes on a new router.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.update)
	r.Delete("/{id}", h.delete)
	for _, fn := range h.extra {
		fn(r)
	}
	return r
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ps, err := h.store.List(r.Context())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if ps == nil {
		ps = []Project{}
	}
	httpx.JSON(w, http.StatusOK, ps)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, ok := readInput(w, r)
	if !ok {
		return
	}
	p, err := h.store.Create(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+strconv.FormatInt(p.ID, 10))
	httpx.JSON(w, http.StatusCreated, p)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	in, ok := readInput(w, r)
	if !ok {
		return
	}
	p, err := h.store.Update(r.Context(), id, in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.store.Get(r.Context(), id); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	if h.beforeDelete != nil {
		if err := h.beforeDelete(r.Context(), id); err != nil {
			writeStoreErr(w, r, err)
			return
		}
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readInput(w http.ResponseWriter, r *http.Request) (Input, bool) {
	var in Input
	if !httpx.Decode(w, r, &in) {
		return in, false
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		var ve *httpx.ValidationError
		if errors.As(err, &ve) {
			httpx.Validation(w, ve)
			return in, false
		}
		httpx.Internal(w, r, err)
		return in, false
	}
	return in, true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, ErrNotFound.Error())
		return 0, false
	}
	return id, true
}

func writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, httpx.CodeConflict, err.Error())
	default:
		httpx.Internal(w, r, err)
	}
}
