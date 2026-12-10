// Package app
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/cache"
	"github.com/z-pr/bron/internal/config"
	"github.com/z-pr/bron/internal/handler"
	"github.com/z-pr/bron/internal/logger"
	"github.com/z-pr/bron/internal/openapi"
	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/router"
	"github.com/z-pr/bron/internal/server"
	"github.com/z-pr/bron/internal/service"
	"github.com/z-pr/bron/internal/storage"
	"github.com/z-pr/bron/internal/worker"
)

const staffActivationLinkTTL = 24 * time.Hour

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if _, err := logger.Init(cfg.LogLevel, cfg.LogFormat); err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer cancel()

	pp, err := storage.NewPostgresPool(ctx, dsn(cfg))
	if err != nil {
		return fmt.Errorf("postgres pool: %w", err)
	}
	defer pp.Close()

	if err := storage.Migrate(pp); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	rc, err := storage.NewRedisClient(
		ctx,
		cfg.RedisAddr,
		cfg.RedisPassword,
		cfg.RedisDB,
	)
	if err != nil {
		return fmt.Errorf("redis client: %w", err)
	}
	defer rc.Close()

	jtiStore := cache.NewJTIStore(rc)
	hotelCache := cache.NewHotelCache(rc)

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
		&jtiStore,
	)

	us := service.NewUserService(&ur)

	sas := service.NewStaffAuthService(
		&sr,
		&ur,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		cfg.AccessTTL,
		&jtiStore,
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
		cfg.LinkSecret,
		cfg.AccessSecret,
		cfg.RefreshSecret,
		staffActivationLinkTTL,
		cfg.AccessTTL,
	)

	act := service.NewStaffActivityService(&sar)
	hs := service.NewHotelService(&hr, &act, &hotelCache)
	hrs := service.NewHotelRoomService(&hr, &act)
	bs := service.NewBookingService(&br)
	rs := service.NewRefundService(&rr)

	openapi.Mount(r)

	r.Route("/api/v1", func(r chi.Router) {
		handler.MountUsers(r, &as, &us, &rs, cfg.AccessSecret, &jtiStore)

		handler.MountStaff(
			r,
			&sas,
			&ss,
			&us,
			&als,
			&act,
			&rs,
			cfg.AccessSecret,
			&jtiStore,
		)

		handler.MountHotels(r, &hs, &hrs, cfg.AccessSecret, &jtiStore)
		handler.MountBookings(r, &bs, cfg.AccessSecret, &jtiStore)
	})

	workerCtx, cancelWorkers := context.WithCancel(ctx)
	defer cancelWorkers()

	waitWorkers := worker.New(
		worker.CompleteExpiredHotelBookings(br.CompleteExpiredHotelBookings),
		worker.DeleteExpiredSessions(ur.DeleteExpiredSessions),
		worker.RevokeExpiredActivationLinks(alr.RevokeExpiredActivationLinks),
		worker.PurgeExpiredUsers(ur.PurgeExpiredUsers),
	).Start(workerCtx)

	var pprofServer *server.Server
	if cfg.PprofAddr != "" {
		ps := server.NewPprof(cfg.PprofAddr)
		pprofServer = &ps
		go func() {
			slog.Info("pprof listening", "addr", cfg.PprofAddr)
			if err := ps.Start(); err != nil &&
				!errors.Is(err, http.ErrServerClosed) {
				slog.Error("pprof server failed", "err", err)
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Start()
	}()

	select {
	case <-ctx.Done():
		cancelWorkers()

		shutdownCtx, cancelShutdown := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancelShutdown()

		shutdownErr := s.Shutdown(shutdownCtx)
		if pprofServer != nil {
			if err := pprofServer.Shutdown(shutdownCtx); err != nil {
				slog.Error("pprof shutdown failed", "err", err)
			}
		}
		waitWorkers()
		if shutdownErr != nil {
			if !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("shutdown: %w", shutdownErr)
			}
		}

		return nil

	case err := <-errCh:
		cancelWorkers()
		if pprofServer != nil {
			pprofCtx, cancelPprof := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			if serr := pprofServer.Shutdown(pprofCtx); serr != nil {
				slog.Error("pprof shutdown failed", "err", serr)
			}
			cancelPprof()
		}
		waitWorkers()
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
