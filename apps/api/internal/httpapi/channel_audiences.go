package httpapi

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func (s *Server) getChannelAudience(w http.ResponseWriter, r *http.Request) {
	act, err := s.currentActor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if act.botTokenID != "" || act.user.Kind != "human" {
		writeError(w, http.StatusForbidden, errors.New("channel audiences require a workspace owner session"))
		return
	}
	audience, err := s.store.GetChannelAudience(r.Context(), chi.URLParam(r, "channel_id"), act.user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, errChannelNotFound)
		return
	}
	writeResult(w, audience, err)
}
func (s *Server) setChannelAudience(w http.ResponseWriter, r *http.Request) {
	act, err := s.currentActor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if act.botTokenID != "" || act.user.Kind != "human" {
		writeError(w, http.StatusForbidden, errors.New("channel audiences require a workspace owner session"))
		return
	}
	var body struct {
		Restricted    *bool     `json:"restricted"`
		MemberUserIDs *[]string `json:"member_user_ids"`
	}
	if err = readJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.Restricted == nil || body.MemberUserIDs == nil {
		writeError(w, http.StatusBadRequest, errors.New("restricted and member_user_ids are required"))
		return
	}
	audience, event, err := s.store.SetChannelAudience(r.Context(), chi.URLParam(r, "channel_id"), act.user.ID, store.ChannelAudience{Restricted: *body.Restricted, MemberUserIDs: *body.MemberUserIDs})
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, errChannelNotFound)
		return
	}
	if err == nil {
		s.publishEvent(r.Context(), event)
	}
	writeResult(w, map[string]any{"audience": audience, "event": event}, err)
}
