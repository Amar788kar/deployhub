package deployment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
)

func TestLogsWebSocketReplaysThenStreams(t *testing.T) {
	en := newEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	d, err := en.e.Deploy(ctx, 1) // writes "deployment queued"
	if err != nil {
		t.Fatal(err)
	}

	h := NewHandler(en.e, en.store, nil)
	r := chi.NewRouter()
	r.Get("/deployments/{id}/logs/ws", h.LogsWebSocket)
	srv := httptest.NewServer(r)
	defer srv.Close()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/deployments/1/logs/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()

	read := func() Event {
		t.Helper()
		_, b, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var ev Event
		if err := json.Unmarshal(b, &ev); err != nil {
			t.Fatal(err)
		}
		return ev
	}

	if ev := read(); ev.Type != EventLog || ev.Log.Line != "deployment queued" {
		t.Fatalf("first event %+v", ev)
	}
	if ev := read(); ev.Type != EventStatus || ev.Status != StatusQueued || ev.Final {
		t.Fatalf("status event %+v", ev)
	}

	// Wait until the handler is subscribed, then run the deployment.
	for en.e.hub.Subscribers(d.ID) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	go func() {
		for {
			d, ok, err := en.store.ClaimNext(context.Background())
			if err != nil || !ok {
				return
			}
			en.e.process(context.Background(), d)
		}
	}()

	var lines []string
	for {
		ev := read()
		if ev.Type == EventLog {
			lines = append(lines, ev.Log.Line)
			continue
		}
		if ev.Final {
			if ev.Status != StatusRunning {
				t.Fatalf("final status %s", ev.Status)
			}
			break
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "running at http://apps.local") {
		t.Fatalf("live lines: %v", lines)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("close: %v", err)
	}

	// A finished deployment replays everything after ?after= and closes.
	conn2, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/deployments/1/logs/ws?after=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn2.CloseNow() }()
	n := 0
	for {
		_, b, err := conn2.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) != websocket.StatusNormalClosure {
				t.Fatal(err)
			}
			break
		}
		var ev Event
		_ = json.Unmarshal(b, &ev)
		if ev.Type == EventLog {
			if ev.Log.ID <= 1 {
				t.Fatalf("got line %d despite after=1", ev.Log.ID)
			}
			n++
		}
	}
	if n != len(lines) {
		t.Fatalf("replayed %d lines, streamed %d", n, len(lines))
	}
}

func TestLogsWebSocketUnknownDeployment(t *testing.T) {
	en := newEnv(t)
	h := NewHandler(en.e, en.store, nil)
	r := chi.NewRouter()
	r.Get("/deployments/{id}/logs/ws", h.LogsWebSocket)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/deployments/42/logs/ws", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestWriteErrMapping(t *testing.T) {
	cases := map[error]int{
		ErrNotFound:         404,
		ErrActiveDeployment: 409,
		ErrAlreadyRunning:   409,
		ErrNotRollbackable:  422,
		errors.New("boom"):  500,
	}
	for err, want := range cases {
		rec := httptest.NewRecorder()
		writeErr(rec, httptest.NewRequest(http.MethodGet, "/", nil), err)
		if rec.Code != want {
			t.Errorf("%v: %d, want %d", err, rec.Code, want)
		}
	}
}
