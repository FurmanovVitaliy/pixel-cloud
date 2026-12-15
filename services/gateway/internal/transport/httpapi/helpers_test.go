package httpapi

import "log/slog"

var discardLog = slog.New(slog.DiscardHandler)
