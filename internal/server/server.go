// Package server
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type Server struct {
	s *http.Server
}

func New(addr string, h http.Handler) Server {
	return Server{
		s: &http.Server{
			Addr:           addr,
			Handler:        h,
			ReadTimeout:    time.Second * 5,
			WriteTimeout:   time.Second * 5,
			IdleTimeout:    time.Minute,
			MaxHeaderBytes: 1 << 10,
			ErrorLog: slog.NewLogLogger(
				slog.Default().Handler(),
				slog.LevelError,
			),
		},
	}
}

func (s Server) Start() error {
	return s.s.ListenAndServe()
}

func (s Server) Shutdown(ctx context.Context) error {
	return s.s.Shutdown(ctx)
}
