package app

import (
	"context"
	"fmt"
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

func RunUsers() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if _, err := logger.Init(cfg.LogLevel, cfg.LogFormat); err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	pp, err := storage.NewPostgresPool(ctx, dsn(cfg))
	if err != nil {
		return fmt.Errorf("postgres pool: %w", err)
	}
	defer pp.Close()

	if err := storage.Migrate(pp); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	r := router.New(cfg.RateLimit)
	s := server.New(cfg.Addr, r)

	ur := repository.NewUserRepository(pp, cfg.RefreshTTL)

	as := service.NewAuthService(
		&ur,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
	)

	us := service.NewUserService(&ur)

	handler.RegisterAuthHandler(&as, r, cfg.AccessSecret)
	handler.RegisterMeHandler(&us, r, cfg.AccessSecret)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Start()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()

		if err := s.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil

	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	}
}

func dsn(cfg config.Config) string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBName,
	)
}
