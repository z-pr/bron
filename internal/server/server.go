// Package server
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type Server struct {
	s   *http.Server
	log *slog.Logger
}

func New(addr string, h http.Handler, lg *slog.Logger) Server {
	return Server{
		s: &http.Server{
			Addr:           addr,
			Handler:        h,
			ReadTimeout:    time.Second * 5,
			WriteTimeout:   time.Second * 5,
			IdleTimeout:    time.Minute,
			MaxHeaderBytes: 1 << 10,
			ErrorLog:       slog.NewLogLogger(lg.Handler(), slog.LevelError),
		},
		log: lg,
	}
}

func (s Server) Start() error {
	return s.s.ListenAndServe()
}

func (s Server) Shutdown(ctx context.Context) error {
	return s.s.Shutdown(ctx)
}
