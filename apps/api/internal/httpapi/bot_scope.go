package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func (s *Server) requireCreateUpload(w http.ResponseWriter, r *http.Request, act actor, uploadID, nonce, channelID, conversationID string) bool {
	uploadID = strings.TrimSpace(uploadID)
	if uploadID == "" {
		return true
	}
	if err := act.requireScope("uploads:write"); err != nil {
		writeError(w, http.StatusForbidden, err)
		return false
	}
	upload, err := s.store.GetUpload(r.Context(), uploadID, act.user.ID)
	if err != nil {
		writeError(w, http.StatusForbidden, uploadLookupError(err))
		return false
	}
	sameMessageID := ""
	var nonceErr error
	if act.botTokenID != "" && strings.TrimSpace(nonce) != "" {
		existing, err := s.store.GetMessageByNonce(r.Context(), act.user.ID, nonce)
		switch {
		case err == nil && ((channelID != "" && existing.ChannelID != channelID) || (conversationID != "" && existing.DirectConversationID != conversationID)):
			nonceErr = store.ErrClientNonceConflict
		case err == nil:
			sameMessageID = existing.ID
		case errors.Is(err, sql.ErrNoRows):
		default:
			nonceErr = err
		}
	}
	if !s.requireBotUploadResource(w, r, act, upload, sameMessageID, http.StatusForbidden) {
		return false
	}
	if nonceErr != nil {
		writeStoreError(w, nonceErr)
		return false
	}
	return true
}

var errUploadNotFound = errors.New("upload not found")

func uploadLookupError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errUploadNotFound
	}
	return err
}

var errChannelNotFound = errors.New("channel not found")

func (s *Server) requireBotChannelWorkspace(w http.ResponseWriter, r *http.Request, act actor, channelID string) bool {
	channel, err := s.store.GetChannel(r.Context(), channelID, act.user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, errChannelNotFound)
		return false
	}
	if err != nil && act.botTokenID == "" {
		writeStoreError(w, err)
		return false
	}
	return s.requireBotWorkspace(w, act, channel.WorkspaceID, err)
}

var errMessageNotFound = errors.New("message not found")

func (s *Server) requireBotMessageWorkspace(w http.ResponseWriter, r *http.Request, act actor, messageID string) (store.Message, bool) {
	message, err := s.store.GetMessage(r.Context(), messageID, act.user.ID)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrModerationRestricted) {
		writeError(w, http.StatusNotFound, errMessageNotFound)
		return store.Message{}, false
	}
	if err != nil && act.botTokenID == "" {
		writeStoreError(w, err)
		return store.Message{}, false
	}
	return message, s.requireBotWorkspace(w, act, message.WorkspaceID, err)
}

func (s *Server) requireBotMessageResource(w http.ResponseWriter, r *http.Request, act actor, messageID, directScope string) (store.Message, bool) {
	message, ok := s.requireBotMessageWorkspace(w, r, act, messageID)
	if !ok {
		return store.Message{}, false
	}
	if !requireBotMessageDirectScope(w, act, message, directScope) {
		return store.Message{}, false
	}
	return message, true
}

func requireBotMessageDirectScope(w http.ResponseWriter, act actor, message store.Message, directScope string) bool {
	if act.botTokenID != "" && message.DirectConversationID != "" {
		if err := act.requireScope(directScope); err != nil {
			writeError(w, http.StatusForbidden, err)
			return false
		}
	}
	return true
}

func (s *Server) requireBotUploadResource(w http.ResponseWriter, r *http.Request, act actor, upload store.Upload, sameMessageID string, missingStatus int) bool {
	if act.requireWorkspace(upload.WorkspaceID) != nil {
		writeError(w, missingStatus, errUploadNotFound)
		return false
	}
	if act.botTokenID == "" {
		return true
	}
	var (
		hasDirectAttachment bool
		err                 error
	)
	if sameMessageID != "" {
		hasDirectAttachment, err = s.store.UploadHasOtherDirectMessageAttachment(r.Context(), upload.ID, sameMessageID)
	} else {
		hasDirectAttachment, err = s.store.UploadHasDirectMessageAttachment(r.Context(), upload.ID)
	}
	if err != nil {
		writeError(w, http.StatusForbidden, err)
		return false
	}
	if hasDirectAttachment && act.requireScope("dms:read") != nil {
		writeError(w, missingStatus, errUploadNotFound)
		return false
	}
	return true
}

var errDirectConversationNotFound = errors.New("direct conversation not found")

func writeDirectConversationResult(w http.ResponseWriter, body any, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, errDirectConversationNotFound)
		return
	}
	writeResult(w, body, err)
}

func (s *Server) requireBotDirectWorkspace(w http.ResponseWriter, r *http.Request, act actor, conversationID string) bool {
	dm, err := s.store.GetDirectConversation(r.Context(), conversationID, act.user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, errDirectConversationNotFound)
		return false
	}
	if err != nil && act.botTokenID == "" {
		writeStoreError(w, err)
		return false
	}
	return s.requireBotWorkspace(w, act, dm.WorkspaceID, err)
}

func (s *Server) requireBotWorkspace(w http.ResponseWriter, act actor, workspaceID string, err error) bool {
	if act.botTokenID == "" {
		return true
	}
	if err != nil {
		writeError(w, http.StatusForbidden, err)
		return false
	}
	if err := act.requireWorkspace(workspaceID); err != nil {
		writeError(w, http.StatusForbidden, err)
		return false
	}
	return true
}
