// Package logging constructs the service's structured logger.
package logging

import (
	"io"
	"log/slog"
)

// New returns a structured logger. Production emits JSON for log collectors;
// development emits human-readable key=value records. Records never include
// request bodies, query strings, origin values or headers.
func New(level slog.Level, production bool, output io.Writer) *slog.Logger {
	options := &slog.HandlerOptions{
		Level:     level,
		AddSource: false,
	}
	var handler slog.Handler
	if production {
		handler = slog.NewJSONHandler(output, options)
	} else {
		handler = slog.NewTextHandler(output, options)
	}
	return slog.New(handler).With("service", "peerdrop-signaling")
}
