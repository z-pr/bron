// Package app
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/config"
	"github.com/z-pr/bron/internal/handler"
	"github.com/z-pr/bron/internal/logger"
	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/router"
	"github.com/z-pr/bron/internal/server"
	"github.com/z-pr/bron/internal/service"
	"github.com/z-pr/bron/internal/storage"
)

const staffActivationLinkTTL = 24 * time.Hour

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if cfg.LinkSecret == "" {
		return fmt.Errorf("link_secret is required")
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
	sr := repository.NewStaffRepository(pp)
	alr := repository.NewActivationLinkRepository(pp)
	hr := repository.NewHotelRepository(pp)
	sar := repository.NewStaffActivityRepository(pp)
	br := repository.NewBookingRepository(pp)
	rr := repository.NewRefundRepository(pp)

	seeded, err := service.EnsureAdmin(
		ctx,
		&sr,
		cfg.AdminLogin,
		cfg.AdminPassword,
	)
	if err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}

	if seeded {
		slog.Info("admin account synced from the environment")
	}

	as := service.NewAuthService(
		&ur,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
	)

	us := service.NewUserService(&ur)

	sas := service.NewStaffAuthService(
		&sr,
		&ur,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
	)

	ss := service.NewStaffService(
		&sr,
		&alr,
		staffActivationLinkTTL,
		cfg.LinkSecret,
	)

	als := service.NewActivationLinkService(
		&alr,
		&ur,
		staffActivationLinkTTL,
		cfg.LinkSecret,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
	)

	act := service.NewStaffActivityService(&sar)
	hs := service.NewHotelService(&hr, &act)
	hrs := service.NewHotelRoomService(&hr, &act)
	bs := service.NewBookingService(&br)
	rs := service.NewRefundService(&rr)

	r.Route("/api/v1", func(r chi.Router) {
		handler.MountUsers(r, &as, &us, &rs, cfg.AccessSecret)
		handler.MountStaff(r, &sas, &ss, &us, &als, &act, &rs, cfg.AccessSecret)
		handler.MountHotels(r, &hs, &hrs, cfg.AccessSecret)
		handler.MountBookings(r, &bs, cfg.AccessSecret)
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Start()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancelShutdown := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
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
