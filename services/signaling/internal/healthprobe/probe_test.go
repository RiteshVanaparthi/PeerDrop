package healthprobe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func noRedirectClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		statusCode int
		body       string
		wantError  bool
	}{
		{
			name:       "healthy",
			statusCode: http.StatusOK,
			body:       `{"status":"ok","service":"peerdrop-signaling"}`,
		},
		{
			name:       "healthy with future fields",
			statusCode: http.StatusOK,
			body:       `{"status":"ok","service":"peerdrop-signaling","version":"0.2.0"}`,
		},
		{
			name:       "non 200 status",
			statusCode: http.StatusServiceUnavailable,
			body:       `{"status":"ok","service":"peerdrop-signaling"}`,
			wantError:  true,
		},
		{
			name:       "malformed json",
			statusCode: http.StatusOK,
			body:       `{"status":`,
			wantError:  true,
		},
		{
			name:       "wrong status field",
			statusCode: http.StatusOK,
			body:       `{"status":"degraded","service":"peerdrop-signaling"}`,
			wantError:  true,
		},
		{
			name:       "wrong service field",
			statusCode: http.StatusOK,
			body:       `{"status":"ok","service":"other-service"}`,
			wantError:  true,
		},
		{
			name:       "oversized body",
			statusCode: http.StatusOK,
			body:       `{"status":"ok","service":"peerdrop-signaling","padding":"` + strings.Repeat("a", maxResponseBytes) + `"}`,
			wantError:  true,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}
				if got := r.Header.Get("Accept"); got != "application/json" {
					t.Errorf("Accept = %q, want application/json", got)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.statusCode)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			err := Check(context.Background(), noRedirectClient(), server.URL)
			if test.wantError && err == nil {
				t.Fatal("Check() = nil, want error")
			}
			if !test.wantError && err != nil {
				t.Fatalf("Check() error = %v, want nil", err)
			}
		})
	}
}

func TestCheckRejectsRedirect(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			http.Redirect(w, r, "/other", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"peerdrop-signaling"}`))
	}))
	defer server.Close()

	if err := Check(context.Background(), noRedirectClient(), server.URL+"/healthz"); err == nil {
		t.Fatal("Check() followed a redirect or accepted its response, want error")
	}
}

func TestCheckInputValidation(t *testing.T) {
	t.Parallel()

	client := noRedirectClient()
	for _, rawURL := range []string{
		"",
		"not-a-url",
		"/healthz",
		"ftp://example.test/healthz",
		"http://user:password@example.test/healthz",
		"https:///healthz",
	} {
		if err := Check(context.Background(), client, rawURL); err == nil {
			t.Errorf("Check(%q) = nil, want error", rawURL)
		}
	}

	if err := Check(context.Background(), nil, "http://127.0.0.1:8080/healthz"); err == nil {
		t.Error("Check() with nil client = nil, want error")
	}
}

func TestCheckFailsWhenContextCancelled(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"peerdrop-signaling"}`))
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Check(ctx, noRedirectClient(), server.URL); err == nil {
		t.Fatal("Check() = nil with cancelled context, want error")
	}
}
