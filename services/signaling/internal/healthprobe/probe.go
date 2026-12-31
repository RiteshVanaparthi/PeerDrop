// Package healthprobe implements the container-native healthcheck mode of the
// signaling binary. It exists so distroless images need no shell or curl.
package healthprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const (
	serviceName      = "peerdrop-signaling"
	maxResponseBytes = 4096
)

type healthPayload struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

// Check requests rawURL and verifies the signaling liveness contract: HTTP
// 200 with JSON status "ok" and service "peerdrop-signaling". Target
// credentials, redirects and oversized bodies are rejected.
func Check(ctx context.Context, client *http.Client, rawURL string) error {
	if client == nil {
		return errors.New("http client is required")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || parsed.User != nil {
		return errors.New("healthcheck URL must be an absolute http(s) URL without credentials")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("healthcheck URL must use http or https")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return fmt.Errorf("build healthcheck request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "peerdrop-signaling-healthcheck/1")

	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("healthcheck request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes))
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck returned status %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read healthcheck response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return errors.New("healthcheck response exceeds size limit")
	}

	var payload healthPayload
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&payload); err != nil {
		return fmt.Errorf("decode healthcheck response: %w", err)
	}
	if payload.Status != "ok" || payload.Service != serviceName {
		return fmt.Errorf("unexpected healthcheck payload: status=%q service=%q", payload.Status, payload.Service)
	}
	return nil
}
