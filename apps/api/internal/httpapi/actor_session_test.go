package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnknownOrRevokedBearerGetsASignInAgainError(t *testing.T) {
	fixture := newRealtimeSessionFixture(t, "ended-session@example.com", 0)
	ctx := context.Background()
	revoked, err := fixture.store.CreateSession(ctx, fixture.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.RevokeSession(ctx, revoked.Token); err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{"revoked": revoked.Token, "never issued": "sst_never_issued"} {
		if _, err := fixture.server.sessionUser(ctx, token); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("%s session error = %v, want sql.ErrNoRows identity", name, err)
		}
		for _, transport := range []string{"bearer", "cookie"} {
			req, err := http.NewRequest(http.MethodGet, fixture.http.URL+"/api/me", nil)
			if err != nil {
				t.Fatal(err)
			}
			if transport == "bearer" {
				req.Header.Set("Authorization", "Bearer "+token)
			} else {
				req.AddCookie(&http.Cookie{Name: fixture.server.cookies.Session, Value: token})
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			var body struct {
				Error string `json:"error"`
			}
			err = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s bearer returned HTTP %d, want 401", name, resp.StatusCode)
			}
			if strings.Contains(body.Error, "sql") || !strings.Contains(body.Error, "sign in again") {
				t.Errorf("%s bearer error = %q, want a sign-in-again message without database text", name, body.Error)
			}
		}
	}
}

func TestUnknownDevelopmentUserHeaderNamesTheHeader(t *testing.T) {
	fixture := newRealtimeSessionFixture(t, "dev-header@example.com", 0)
	local := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/me", nil)
	local.RemoteAddr = "127.0.0.1:40000"
	local.Header.Set("X-ClickClack-User", "usr_never_created")
	if _, err := fixture.server.currentActor(local); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unknown development user error = %v, want sql.ErrNoRows identity", err)
	}
	for name, tc := range map[string]struct {
		userID     string
		wantStatus int
	}{
		"unknown": {userID: "usr_never_created", wantStatus: http.StatusUnauthorized},
		"known":   {userID: fixture.owner.ID, wantStatus: http.StatusOK},
	} {
		req, err := http.NewRequest(http.MethodGet, fixture.http.URL+"/api/me", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-ClickClack-User", tc.userID)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Error string `json:"error"`
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tc.wantStatus {
			t.Errorf("%s user returned HTTP %d, want %d", name, resp.StatusCode, tc.wantStatus)
		}
		if tc.wantStatus == http.StatusUnauthorized &&
			(strings.Contains(body.Error, "sql") || !strings.Contains(body.Error, "X-ClickClack-User")) {
			t.Errorf("%s user error = %q, want one naming X-ClickClack-User without database text", name, body.Error)
		}
	}
}
