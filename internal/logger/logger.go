package logger

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

var levels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

func parseLevel(v string) (slog.Level, error) {
	if v == "" {
		return slog.LevelInfo, nil
	}

	if l, ok := levels[strings.ToLower(v)]; ok {
		return l, nil
	}

	n, err := strconv.Atoi(v)
	if err != nil {
		return slog.LevelInfo, fmt.Errorf("unknown log level: %q", v)
	}

	return slog.Level(n), nil
}

func New(level string, format string) (*slog.Logger, error) {
	lvl, err := parseLevel(level)
	if err != nil {
		return nil, err
	}

	var h slog.Handler

	switch strings.ToLower(format) {
	case "text", "console":
		h = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})
	default:
		h = slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})
	}

	logger := slog.New(h)

	slog.SetDefault(logger)

	return logger, nil
}
