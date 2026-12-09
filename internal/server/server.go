// Package server
package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/pprof"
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

func NewPprof(addr string) Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	return Server{
		s: &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: time.Second * 5,
			WriteTimeout:      time.Minute * 2,
			IdleTimeout:       time.Minute,
			MaxHeaderBytes:    1 << 10,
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
