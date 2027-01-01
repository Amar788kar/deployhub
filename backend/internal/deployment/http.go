package deployment

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/Amar788kar/deployhub/backend/internal/httpx"
	"github.com/Amar788kar/deployhub/backend/internal/project"
)

// Handler serves the deployment routes.
type Handler struct {
	engine         *Engine
	store          Store
	originPatterns []string
}

// NewHandler returns a Handler. originPatterns lists the extra hosts allowed
// to open the WebSocket (same-origin requests are always allowed).
func NewHandler(engine *Engine, store Store, originPatterns []string) *Handler {
	return &Handler{engine: engine, store: store, originPatterns: originPatterns}
}

// ProjectRoutes adds /{id}/deployments to the projects router.
func (h *Handler) ProjectRoutes(r chi.Router) {
	r.Post("/{id}/deployments", h.create)
	r.Get("/{id}/deployments", h.listByProject)
}

// Routes returns the /deployments router, except the WebSocket.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/{id}", h.get)
	r.Get("/{id}/logs", h.logs)
	r.Post("/{id}/rollback", h.rollback)
	return r
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.engine.Deploy(r.Context(), id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/deployments/"+strconv.FormatInt(d.ID, 10))
	httpx.JSON(w, http.StatusAccepted, d)
}

func (h *Handler) listByProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.engine.projects.Get(r.Context(), id); err != nil {
		writeErr(w, r, err)
		return
	}
	limit := queryInt(r, "limit", 50, 1, 200)
	ds, err := h.store.ListByProject(r.Context(), id, limit)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, ds)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.store.Get(r.Context(), id); err != nil {
		writeErr(w, r, err)
		return
	}
	after := int64(queryInt(r, "after", 0, 0, 1<<62))
	logs, err := h.store.ListLogs(r.Context(), id, after, queryInt(r, "limit", 1000, 1, 5000))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, logs)
}

func (h *Handler) rollback(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.engine.Rollback(r.Context(), id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/deployments/"+strconv.FormatInt(d.ID, 10))
	httpx.JSON(w, http.StatusAccepted, d)
}

// LogsWebSocket serves GET /deployments/{id}/logs/ws.
//
// It first replays the stored lines with an id above ?after= (default 0),
// then streams new ones. Every message is a JSON Event. When the deployment
// process is over the server sends a final status event and closes with 1000.
func (h *Handler) LogsWebSocket(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.store.Get(r.Context(), id); err != nil {
		writeErr(w, r, err)
		return
	}
	after := int64(queryInt(r, "after", 0, 0, 1<<62))

	// Subscribe before reading the history, so no line falls in between.
	events, cancel := h.engine.hub.Subscribe(id)
	defer cancel()

	// The server's WriteTimeout would cut a long log stream: lift it here.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	_ = rc.SetReadDeadline(time.Time{})

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.originPatterns})
	if err != nil {
		return // Accept already wrote the HTTP error.
	}
	defer func() { _ = conn.CloseNow() }()
	ctx := conn.CloseRead(r.Context())

	send := func(ev Event) error {
		b, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		wctx, c := context.WithTimeout(ctx, 10*time.Second)
		defer c()
		return conn.Write(wctx, websocket.MessageText, b)
	}

	last := after
	for {
		page, err := h.store.ListLogs(ctx, id, last, 1000)
		if err != nil {
			_ = conn.Close(websocket.StatusInternalError, "could not read logs")
			return
		}
		for i := range page {
			if err := send(Event{Type: EventLog, Log: &page[i]}); err != nil {
				return
			}
			last = page[i].ID
		}
		if len(page) < 1000 {
			break
		}
	}

	d, err := h.store.Get(ctx, id)
	if err != nil {
		return
	}
	if d.Status != StatusQueued && d.Status != StatusBuilding {
		_ = send(Event{Type: EventStatus, Status: d.Status, Deployment: &d, Final: true})
		_ = conn.Close(websocket.StatusNormalClosure, "deployment finished")
		return
	}
	if err := send(Event{Type: EventStatus, Status: d.Status, Deployment: &d}); err != nil {
		return
	}

	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			pctx, c := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			c()
			if err != nil {
				return
			}
		case ev, open := <-events:
			if !open {
				// Too slow: the client reconnects with ?after=<last id>.
				_ = conn.Close(websocket.StatusTryAgainLater, "client too slow, reconnect")
				return
			}
			if ev.Type == EventLog && ev.Log.ID <= last {
				continue
			}
			if err := send(ev); err != nil {
				return
			}
			if ev.Type == EventLog {
				last = ev.Log.ID
			}
			if ev.Final {
				_ = conn.Close(websocket.StatusNormalClosure, "deployment finished")
				return
			}
		}
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "not found")
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || v < lo || v > hi {
		return def
	}
	return v
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, project.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case errors.Is(err, ErrActiveDeployment), errors.Is(err, ErrAlreadyRunning), errors.Is(err, project.ErrConflict):
		httpx.Error(w, http.StatusConflict, httpx.CodeConflict, err.Error())
	case errors.Is(err, ErrNotRollbackable):
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidation, err.Error())
	default:
		slog.ErrorContext(r.Context(), "deployment request failed", "err", err)
		httpx.Internal(w, r, err)
	}
}
