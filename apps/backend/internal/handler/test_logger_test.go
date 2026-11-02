package handler

import (
	"io"
	"log/slog"
)

// discardLogger returns a non-nil logger writing to /dev/null so handler
// methods never panic on a nil *slog.Logger in tests.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}