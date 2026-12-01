package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/z-pr/bron/internal/config"
	"github.com/z-pr/bron/internal/handler"
	"github.com/z-pr/bron/internal/logger"
	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/router"
	"github.com/z-pr/bron/internal/server"
	"github.com/z-pr/bron/internal/service"
	"github.com/z-pr/bron/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	lg, err := logger.New(cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	ppCtx, stop := context.WithTimeout(ctx, time.Second*5)
	defer stop()
	pp, err := storage.NewPostgresPool(
		ppCtx,
		fmt.Sprintf(
			"postgres://%s:%s@localhost:5432/%s?sslmode=disable",
			cfg.DBUser,
			cfg.DBPassword,
			cfg.DBName,
		),
	)
	if err != nil {
		lg.Error(err.Error())
		os.Exit(1)
	}

	if err := storage.Migrate(pp); err != nil {
		lg.Error(err.Error())
		os.Exit(1)
	}

	r := router.New()

	s := server.New(cfg.Addr, r, lg)

	ur := repository.NewUserRepository(pp, cfg.RefreshTTL)

	as := service.NewAuthService(
		&ur,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
	)

	us := service.NewUserService(&ur)

	_ = handler.NewAuthHandler(&as, r, cfg.AccessSecret)
	handler.RegisterMeHandler(&us, r, cfg.AccessSecret)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Start()
	}()

	select {
	case <-ctx.Done():
		cancel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		defer cancel()
		s.Shutdown(ctx)
		pp.Close()
	case err := <-errCh:
		lg.Error(err.Error())
		cancel()
		pp.Close()
	}
}
