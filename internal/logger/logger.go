// Package logger
package logger

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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

func Init(level, format string) (*slog.Logger, error) {
	lvl, err := parseLevel(level)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{
		Level:     lvl,
		AddSource: true,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Value.Kind() != slog.KindAny {
				return a
			}

			src, ok := a.Value.Any().(*slog.Source)
			if !ok {
				return a
			}

			a.Value = slog.StringValue(shortSource(src))

			return a
		},
	}

	var h slog.Handler

	switch strings.ToLower(format) {
	case "json":
		h = slog.NewJSONHandler(os.Stderr, opts)
	case "text", "console":
		h = slog.NewTextHandler(os.Stderr, opts)
	default:
		return nil, fmt.Errorf(
			"unknown log format: %q (want json, text or console)",
			format,
		)
	}

	logger := slog.New(h)

	slog.SetDefault(logger)

	return logger, nil
}

func shortSource(src *slog.Source) string {
	dir := filepath.Dir(src.File)
	parent := filepath.Base(filepath.Dir(dir))

	if parent == "." || parent == string(filepath.Separator) {
		parent = ""
	}

	kept := filepath.Join(parent, filepath.Base(dir), filepath.Base(src.File))

	return kept + ":" + strconv.Itoa(src.Line)
}
