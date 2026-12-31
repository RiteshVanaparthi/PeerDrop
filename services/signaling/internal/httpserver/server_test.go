package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/config"
	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/logging"
)

const allowedOrigin = "https://app.peerdrop.test"

func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(func(key string) (string, bool) {
		values := map[string]string{
			"PEERDROP_ENV":          "production",
			"ALLOWED_ORIGINS":       allowedOrigin,
			"SIGNALING_LISTEN_ADDR": "127.0.0.1:8080",
			"LOG_LEVEL":             "info",
		}
		value, ok := values[key]
		return value, ok
	})
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	return cfg
}

func testServer(t *testing.T, output *bytes.Buffer) *Server {
	t.Helper()
	if output == nil {
		output = &bytes.Buffer{}
	}
	logger := logging.New(slog.LevelDebug, false, output)
	return New(testConfig(t), logger)
}

func performRequest(handler http.Handler, method, target string, headers map[string][]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, nil)
	request.RemoteAddr = "192.0.2.10:54321"
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func assertSecurityHeaders(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Content-Type":                 "application/json; charset=utf-8",
		"Cache-Control":                "no-store",
	}
	for header, value := range want {
		if got := recorder.Header().Get(header); got != value {
			t.Errorf("header %s = %q, want %q", header, got, value)
		}
	}
}

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response body is not JSON: %v (%q)", err, recorder.Body.String())
	}
	return payload
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	server := testServer(t, &logs)
	recorder := performRequest(server.Handler(), http.MethodGet, "/healthz?token=must-not-be-logged", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	assertSecurityHeaders(t, recorder)
	payload := decodeBody(t, recorder)
	if payload["status"] != "ok" || payload["service"] != "peerdrop-signaling" {
		t.Errorf("payload = %v, want status ok and service peerdrop-signaling", payload)
	}
	if len(payload) != 2 {
		t.Errorf("payload has unexpected fields: %v", payload)
	}
	if logs.Len() != 0 {
		t.Errorf("successful health check wrote logs: %q", logs.String())
	}
}

func TestReadyzTransitionsToDraining(t *testing.T) {
	t.Parallel()

	server := testServer(t, nil)
	handler := server.Handler()

	recorder := performRequest(handler, http.MethodGet, "/readyz", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status before shutdown = %d, want 200", recorder.Code)
	}
	assertSecurityHeaders(t, recorder)
	payload := decodeBody(t, recorder)
	if payload["status"] != "ready" || payload["service"] != "peerdrop-signaling" {
		t.Errorf("payload = %v, want ready", payload)
	}
	checks, ok := payload["checks"].(map[string]any)
	if !ok || checks["signaling"] != "ok" {
		t.Errorf("checks = %v, want signaling ok", payload["checks"])
	}

	if err := server.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}

	recorder = performRequest(handler, http.MethodGet, "/readyz", nil)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status while draining = %d, want 503", recorder.Code)
	}
	assertSecurityHeaders(t, recorder)
	payload = decodeBody(t, recorder)
	if payload["status"] != "not_ready" {
		t.Errorf("payload = %v, want not_ready", payload)
	}
	checks, ok = payload["checks"].(map[string]any)
	if !ok || checks["signaling"] != "draining" {
		t.Errorf("checks = %v, want signaling draining", payload["checks"])
	}
}

func TestMethodNotAllowed(t *testing.T) {
	t.Parallel()

	server := testServer(t, nil)
	for _, path := range []string{"/healthz", "/readyz", "/ws"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
			recorder := performRequest(server.Handler(), method, path, nil)
			if recorder.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s status = %d, want 405", method, path, recorder.Code)
			}
			if got := recorder.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("%s %s Allow = %q, want GET, HEAD", method, path, got)
			}
			payload := decodeBody(t, recorder)
			errorBody := payload["error"].(map[string]any)
			if errorBody["code"] != "METHOD_NOT_ALLOWED" {
				t.Errorf("%s %s code = %v, want METHOD_NOT_ALLOWED", method, path, errorBody["code"])
			}
			assertSecurityHeaders(t, recorder)
		}
	}
}

func TestUnknownRoutesReturnJSONWithoutLeakingPathIntoLogs(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	server := testServer(t, &logs)
	for _, target := range []string{"/", "/api/transfer", "/healthz/", "/invite/SECRET-TOKEN?key=SECRET"} {
		recorder := performRequest(server.Handler(), http.MethodGet, target, nil)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", target, recorder.Code)
		}
		assertSecurityHeaders(t, recorder)
		payload := decodeBody(t, recorder)
		errorBody := payload["error"].(map[string]any)
		if errorBody["code"] != "NOT_FOUND" || errorBody["message"] != "No such endpoint." {
			t.Errorf("GET %s error = %v", target, errorBody)
		}
	}

	logOutput := logs.String()
	for _, secret := range []string{"SECRET-TOKEN", "SECRET", "key=", "/invite/"} {
		if strings.Contains(logOutput, secret) {
			t.Errorf("logs leaked %q: %s", secret, logOutput)
		}
	}
	if !strings.Contains(logOutput, "http.route=unmatched") {
		t.Errorf("logs missing unmatched route label: %s", logOutput)
	}
	if !strings.Contains(logOutput, "client.ip=192.0.2.10") {
		t.Errorf("logs missing client IP: %s", logOutput)
	}
}

func TestWebSocketEndpointEnforcesOriginAllowlistBeforeNotImplemented(t *testing.T) {
	t.Parallel()

	server := testServer(t, nil)
	handler := server.Handler()

	tests := []struct {
		name       string
		origins    []string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "allowed origin",
			origins:    []string{allowedOrigin},
			wantStatus: http.StatusNotImplemented,
			wantCode:   "NOT_IMPLEMENTED",
		},
		{
			name:       "allowed origin case and default port normalized",
			origins:    []string{"HTTPS://APP.PEERDROP.TEST:443"},
			wantStatus: http.StatusNotImplemented,
			wantCode:   "NOT_IMPLEMENTED",
		},
		{
			name:       "disallowed origin",
			origins:    []string{"https://evil.example"},
			wantStatus: http.StatusForbidden,
			wantCode:   "ORIGIN_NOT_ALLOWED",
		},
		{
			name:       "subdomain of allowed origin",
			origins:    []string{"https://sub.app.peerdrop.test"},
			wantStatus: http.StatusForbidden,
			wantCode:   "ORIGIN_NOT_ALLOWED",
		},
		{
			name:       "null origin",
			origins:    []string{"null"},
			wantStatus: http.StatusForbidden,
			wantCode:   "ORIGIN_NOT_ALLOWED",
		},
		{
			name:       "multiple origins",
			origins:    []string{allowedOrigin, "https://evil.example"},
			wantStatus: http.StatusForbidden,
			wantCode:   "ORIGIN_NOT_ALLOWED",
		},
		{
			name:       "missing origin header",
			origins:    nil,
			wantStatus: http.StatusForbidden,
			wantCode:   "ORIGIN_NOT_ALLOWED",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var headers map[string][]string
			if test.origins != nil {
				headers = map[string][]string{"Origin": test.origins}
			}
			recorder := performRequest(handler, http.MethodGet, "/ws", headers)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			assertSecurityHeaders(t, recorder)
			payload := decodeBody(t, recorder)
			errorBody := payload["error"].(map[string]any)
			if errorBody["code"] != test.wantCode {
				t.Errorf("code = %v, want %s", errorBody["code"], test.wantCode)
			}
		})
	}
}

func TestWebSocketEndpointRejectsQueryStringsWithoutLoggingThem(t *testing.T) {
	t.Parallel()

	for _, target := range []string{"/ws?token=supersecret", "/ws?"} {
		var logs bytes.Buffer
		server := testServer(t, &logs)
		recorder := performRequest(server.Handler(), http.MethodGet, target, map[string][]string{
			"Origin": []string{allowedOrigin},
		})
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400 (%s)", target, recorder.Code, recorder.Body.String())
		}
		assertSecurityHeaders(t, recorder)
		payload := decodeBody(t, recorder)
		errorBody := payload["error"].(map[string]any)
		if errorBody["code"] != "INVALID_REQUEST" {
			t.Errorf("%s code = %v, want INVALID_REQUEST", target, errorBody["code"])
		}
		logOutput := logs.String()
		for _, secret := range []string{"supersecret", "token="} {
			if strings.Contains(logOutput, secret) {
				t.Errorf("%s logs leaked %q: %s", target, secret, logOutput)
			}
		}
	}
}

func TestRejectedRequestsAreLoggedWithoutHeaders(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	server := testServer(t, &logs)
	recorder := performRequest(server.Handler(), http.MethodGet, "/ws?secret=query-value", map[string][]string{
		"Origin": []string{"https://evil.example"},
	})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}

	logOutput := logs.String()
	for _, fragment := range []string{"http request rejected", "http.method=GET", "http.route=/ws", "http.status=403", "client.ip=192.0.2.10"} {
		if !strings.Contains(logOutput, fragment) {
			t.Errorf("logs %q missing %q", logOutput, fragment)
		}
	}
	for _, secret := range []string{"evil.example", "query-value", "secret=", "Origin"} {
		if strings.Contains(logOutput, secret) {
			t.Errorf("logs leaked %q: %s", secret, logOutput)
		}
	}
}

func TestHeadRequestsAreAccepted(t *testing.T) {
	t.Parallel()

	server := testServer(t, nil)
	recorder := performRequest(server.Handler(), http.MethodHead, "/healthz", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != contentTypeJSON {
		t.Errorf("Content-Type = %q, want %q", got, contentTypeJSON)
	}
}
