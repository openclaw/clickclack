package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

var errAmbiguousCookie = errors.New("multiple cookies with the same name are not allowed")

type actor struct {
	user store.User
	// sessionToken is the session this caller authenticated with, empty for
	// every other way of resolving an actor: bot tokens, a trusted-proxy
	// assertion, and the local development fallbacks. Handlers that revoke or
	// revalidate the caller's own session key on it.
	sessionToken string
	// accessSessionToken is the session a trusted-proxy assertion minted for
	// this request and set as the caller's cookie. It is not the credential
	// the caller presented, so handlers that act on that credential ignore
	// it; push registration binds to it so signing out still stops delivery.
	accessSessionToken string
	// developmentFallback marks the loopback development identity, the only
	// actor that is signed in without any session at all.
	developmentFallback bool
	botTokenID          string
	workspaceID         string
	scopes              []string
}

var errSessionLookupUnavailable = errors.New("session verification unavailable; retry later")

// sessionNotFoundError is the 401 text for a token that matches no session
// (never issued, or revoked by sign-out) in place of "sql: no rows in result
// set". It unwraps to the store error, so errors.Is checks keep working.
type sessionNotFoundError struct{ err error }

func (e sessionNotFoundError) Error() string { return "session not found or signed out; sign in again" }

func (e sessionNotFoundError) Unwrap() error { return e.err }

// devUserNotFoundError is the 401 text for an X-ClickClack-User ID that matches
// no user (a typo, or an ID from another data directory) in place of "sql: no
// rows in result set". It unwraps to the store error like sessionNotFoundError.
type devUserNotFoundError struct{ err error }

func (e devUserNotFoundError) Error() string {
	return "X-ClickClack-User does not match any user on this server; use a user ID from this server (CLI: --user-id or CLICKCLACK_USER_ID)"
}

func (e devUserNotFoundError) Unwrap() error { return e.err }

// Only missing or expired sessions invalidate authentication. Backend failures
// must remain retryable across HTTP and already-open realtime connections.
func (s *Server) sessionUser(ctx context.Context, token string) (store.User, error) {
	user, err := s.store.GetSessionUser(ctx, token)
	if errors.Is(err, sql.ErrNoRows) {
		return store.User{}, sessionNotFoundError{err: err}
	}
	if err != nil && !errors.Is(err, store.ErrSessionExpired) {
		return store.User{}, fmt.Errorf("%w: %w", errSessionLookupUnavailable, err)
	}
	return user, err
}

func (s *Server) currentActor(r *http.Request) (actor, error) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if botAuth, err := s.store.GetBotTokenAuth(r.Context(), token); err == nil {
			// Record ingress use once; realtime revalidation stays read-only.
			_ = s.store.RecordBotTokenUse(r.Context(), botAuth.TokenID)
			return actor{
				user:        botAuth.User,
				botTokenID:  botAuth.TokenID,
				workspaceID: botAuth.WorkspaceID,
				scopes:      botAuth.Scopes,
			}, nil
		}
		user, err := s.sessionUser(r.Context(), token)
		if err != nil {
			return actor{}, err
		}
		return actor{user: user, sessionToken: token}, nil
	}
	cookie, err := requestCookie(r, s.cookies.Session)
	if errors.Is(err, errAmbiguousCookie) {
		return actor{}, err
	}
	if err == nil && cookie.Value != "" {
		user, err := s.sessionUser(r.Context(), cookie.Value)
		if err == nil {
			return actor{user: user, sessionToken: cookie.Value}, nil
		}
		if errors.Is(err, errSessionLookupUnavailable) || s.access == nil || r.Header.Get(accessAssertionHeader) == "" {
			return actor{}, err
		}
	}
	if s.access != nil {
		if assertion := r.Header.Get(accessAssertionHeader); assertion != "" {
			if act, err := s.accessActor(r, assertion); err == nil {
				return act, nil
			}
		}
	}
	if s.disableDevAuth {
		return actor{}, errors.New("authentication required")
	}
	if !isLocalDevRequest(r) {
		return actor{}, errors.New("authentication required")
	}
	if id := r.Header.Get("X-ClickClack-User"); id != "" {
		user, err := s.store.GetUser(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return actor{}, devUserNotFoundError{err: err}
		}
		if err == nil && user.DeletedAt != nil {
			return actor{}, errors.New("authentication required")
		}
		return actor{user: user, developmentFallback: true}, err
	}
	user, err := s.store.FirstUser(r.Context())
	return actor{user: user, developmentFallback: true}, err
}

func (a actor) requireScope(scope string) error {
	if a.botTokenID == "" {
		return nil
	}
	if slices.Contains(a.scopes, scope) {
		return nil
	}
	return errors.New("bot token is missing scope " + scope)
}

func (a actor) requireWorkspace(workspaceID string) error {
	if a.botTokenID == "" {
		return nil
	}
	if a.workspaceID == workspaceID {
		return nil
	}
	return errors.New("bot token cannot access this workspace")
}
