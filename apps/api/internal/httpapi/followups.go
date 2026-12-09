package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Server) setPersonalFollowup(w http.ResponseWriter, r *http.Request) {
	act, err := s.currentActor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if err = act.requireScope("messages:read"); err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	id := chi.URLParam(r, "message_id")
	if _, ok := s.requireBotMessageWorkspace(w, r, act, id); !ok {
		return
	}
	var body struct {
		Scope  string `json:"scope"`
		Marked *bool  `json:"marked"`
	}
	if err = readJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.Marked == nil {
		writeError(w, http.StatusBadRequest, errors.New("marked is required"))
		return
	}
	event, err := s.store.SetPersonalFollowup(r.Context(), id, act.user.ID, body.Scope, *body.Marked)
	if err == nil {
		s.publishEvent(r.Context(), event)
	}
	writeResult(w, map[string]any{"event": event}, err)
}

func (s *Server) listPersonalFollowups(w http.ResponseWriter, r *http.Request) {
	act, err := s.currentActor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if err = act.requireScope("messages:read"); err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	workspaceID := chi.URLParam(r, "workspace_id")
	if !s.requireBotWorkspace(w, act, workspaceID, nil) {
		return
	}
	page, err := s.store.ListPersonalFollowups(r.Context(), workspaceID, act.user.ID, r.URL.Query().Get("before"))
	writeResult(w, page, err)
}
