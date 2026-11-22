package server

import (
	"context"
	"net/http"
	"time"
)

type Server struct {
	s *http.Server
}

func New(a string, h http.Handler) Server {
	return Server{
		s: &http.Server{
			Addr:           a,
			Handler:        h,
			ReadTimeout:    time.Second * 5,
			WriteTimeout:   time.Second * 5,
			IdleTimeout:    time.Minute,
			MaxHeaderBytes: 1 << 10,
		},
	}
}

func (s *Server) Start() error {
	return s.s.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.s.Shutdown(ctx)
}
