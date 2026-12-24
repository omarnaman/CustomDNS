package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/onaman/custom_dns/internal/api"
	"github.com/onaman/custom_dns/internal/server/store"
	"github.com/onaman/custom_dns/internal/server/ws"
)

// Notifier is told about every new list version.
type Notifier interface {
	Notify(version int64)
}

// Server exposes the REST API and WebSocket endpoint.
type Server struct {
	store    *store.Store
	hub      *ws.Hub
	notifier Notifier
	mux      *http.ServeMux
}

// New builds an HTTP handler for the DNS translation API.
func New(st *store.Store, hub *ws.Hub, notifier Notifier) *Server {
	s := &Server{store: st, hub: hub, notifier: notifier, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/version", s.handleVersion)
	s.mux.HandleFunc("GET /api/v1/entries", s.handleList)
	s.mux.HandleFunc("POST /api/v1/entries", s.handleCreate)
	s.mux.HandleFunc("PUT /api/v1/entries/{hostname}", s.handleUpdate)
	s.mux.HandleFunc("DELETE /api/v1/entries/{hostname}", s.handleDelete)
	s.mux.Handle("GET /ws", s.hub)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	version, err := s.store.Version(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, api.VersionResponse{Version: version})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	version, entries, err := s.store.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, api.EntriesResponse{Version: version, Entries: entries})
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req api.CreateEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	version, err := s.store.Create(r.Context(), req.Hostname, req.IP)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.listChanged(version)
	writeJSON(w, http.StatusCreated, api.VersionResponse{Version: version})
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	hostname := r.PathValue("hostname")
	var req api.UpdateEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	version, err := s.store.Update(r.Context(), hostname, req.IP)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.listChanged(version)
	writeJSON(w, http.StatusOK, api.VersionResponse{Version: version})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	hostname := r.PathValue("hostname")
	version, err := s.store.Delete(r.Context(), hostname)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.listChanged(version)
	writeJSON(w, http.StatusOK, api.VersionResponse{Version: version})
}

// listChanged announces a new list version to clients and plugins.
func (s *Server) listChanged(version int64) {
	s.hub.BroadcastVersion(version)
	s.notifier.Notify(version)
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrAlreadyExists):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, api.ErrorResponse{Error: strings.TrimSpace(msg)})
}
