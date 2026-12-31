package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunHealthcheck(t *testing.T) {
	t.Parallel()

	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"peerdrop-signaling"}`))
	}))
	defer healthy.Close()

	unhealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer unhealthy.Close()

	tests := []struct {
		name       string
		args       []string
		wantExit   int
		wantStderr string
	}{
		{
			name:     "healthy target exits zero",
			args:     []string{"-healthcheck", healthy.URL + "/healthz"},
			wantExit: exitOK,
		},
		{
			name:       "unhealthy target exits one",
			args:       []string{"-healthcheck", unhealthy.URL + "/healthz"},
			wantExit:   exitRuntimeError,
			wantStderr: "healthcheck failed",
		},
		{
			name:       "invalid url exits one",
			args:       []string{"-healthcheck", "not-a-url"},
			wantExit:   exitRuntimeError,
			wantStderr: "healthcheck failed",
		},
		{
			name:     "help exits zero",
			args:     []string{"-h"},
			wantExit: exitOK,
		},
		{
			name:       "unknown flag exits two",
			args:       []string{"-unknown"},
			wantExit:   exitConfigError,
			wantStderr: "flag provided but not defined",
		},
		{
			name:       "positional argument exits two",
			args:       []string{"unexpected"},
			wantExit:   exitConfigError,
			wantStderr: "unexpected positional arguments",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stderr bytes.Buffer
			exitCode := run(test.args, &stderr)
			if exitCode != test.wantExit {
				t.Fatalf("exit code = %d, want %d (stderr: %s)", exitCode, test.wantExit, stderr.String())
			}
			if test.wantStderr != "" && !strings.Contains(stderr.String(), test.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), test.wantStderr)
			}
		})
	}
}
