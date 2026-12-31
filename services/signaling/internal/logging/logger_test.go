package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestNewProductionEmitsJSONAndHonorsLevel(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	logger := New(slog.LevelInfo, true, &output)
	logger.Debug("filtered")
	logger.Info("started", "port", 8080)

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %q", len(lines), output.String())
	}
	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("log line is not JSON: %v", err)
	}
	if record["msg"] != "started" || record["service"] != "peerdrop-signaling" || record["level"] != "INFO" {
		t.Errorf("unexpected record: %v", record)
	}
	if record["port"] != float64(8080) {
		t.Errorf("port = %v, want 8080", record["port"])
	}
}

func TestNewDevelopmentEmitsText(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	logger := New(slog.LevelDebug, false, &output)
	logger.Debug("checking")

	line := output.String()
	if strings.HasPrefix(strings.TrimSpace(line), "{") {
		t.Fatalf("development log unexpectedly JSON: %q", line)
	}
	for _, fragment := range []string{"msg=checking", "service=peerdrop-signaling", "level=DEBUG"} {
		if !strings.Contains(line, fragment) {
			t.Errorf("log line %q missing %q", line, fragment)
		}
	}
}
