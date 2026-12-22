package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"unbalance/daemon/common"
)

// openAPIRoutes answer without a session: they are how a browser gets one.
var openAPIRoutes = map[string]bool{
	common.APIEndpoint + "/auth/status": true,
	common.APIEndpoint + "/auth/login":  true,
	common.APIEndpoint + "/auth/setup":  true,
}

func TestAPIRequiresSession(t *testing.T) {
	states := map[string]string{
		"before setup":     "",
		"password already": mustHash(t, testPassword),
	}

	for state, hash := range states {
		t.Run(state, func(t *testing.T) {
			ts := newTestServer(t, true, hash)

			checked := 0
			for _, route := range ts.engine.Routes() {
				if !strings.HasPrefix(route.Path, common.APIEndpoint+"/") || openAPIRoutes[route.Path] {
					continue
				}

				// Fill the path parameters with a harmless value.
				path := strings.NewReplacer(":route", "user", "*", "x").Replace(route.Path)
				req := httptest.NewRequest(route.Method, path, strings.NewReader("{}"))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				ts.engine.ServeHTTP(rec, req)

				if rec.Code != http.StatusUnauthorized {
					t.Errorf("%s %s without a session answered %d, want 401", route.Method, route.Path, rec.Code)
				}
				checked++
			}

			if checked < 15 {
				t.Fatalf("checked only %d API routes; the route table looks wrong", checked)
			}
		})
	}
}

func TestWebsocketHandshakeRequiresSession(t *testing.T) {
	states := map[string]string{
		"before setup":     "",
		"password already": mustHash(t, testPassword),
	}

	for state, hash := range states {
		t.Run(state, func(t *testing.T) {
			ts := newTestServer(t, true, hash)

			// A handshake that copies the page's own origin, as a script
			// outside a browser can, still needs a session.
			req := httptest.NewRequest(http.MethodGet, "/ws", nil)
			req.Host = "tower:7090"
			req.Header.Set("Origin", "http://tower:7090")
			req.Header.Set("Connection", "Upgrade")
			req.Header.Set("Upgrade", "websocket")
			req.Header.Set("Sec-WebSocket-Version", "13")
			req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
			rec := httptest.NewRecorder()
			ts.engine.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("websocket handshake without a session answered %d, want 401", rec.Code)
			}
		})
	}
}

func TestNoCORSHeaders(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		ts := newTestServer(t, enabled, mustHash(t, testPassword))

		requests := []*http.Request{
			httptest.NewRequest(http.MethodGet, "/", nil),
			httptest.NewRequest(http.MethodGet, "/api/auth/status", nil),
			httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{}")),
			httptest.NewRequest(http.MethodGet, "/api/plans", nil),
			httptest.NewRequest(http.MethodOptions, "/api/plans", nil),
			httptest.NewRequest(http.MethodOptions, "/api/config/dryRun", nil),
		}

		for _, req := range requests {
			req.Header.Set("Origin", "http://elsewhere.example")
			req.Header.Set("Access-Control-Request-Method", http.MethodPut)
			rec := httptest.NewRecorder()
			ts.engine.ServeHTTP(rec, req)

			for name := range rec.Header() {
				if strings.HasPrefix(name, "Access-Control-") {
					t.Errorf("auth enabled=%v: %s %s sent %s", enabled, req.Method, req.URL.Path, name)
				}
			}
		}
	}
}
