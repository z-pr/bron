//go:build integration

package testutil

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	PostgresImage = "postgres:18-alpine"

	containerDB     = "bron_test"
	containerUser   = "bron"
	containerPass   = "bron"
	readyLogLine    = "database system is ready to accept connections"
	startupTimeout  = 90 * time.Second
	poolDialTimeout = 30 * time.Second
)

var truncateTables = []string{
	"hotels", "sessions", "top_ups", "accounts", "staff", "principals", "users",
}

func Container() (*pgxpool.Pool, func() error, error) {
	ctx := context.Background()

	c, err := tcpostgres.Run(ctx, PostgresImage,
		tcpostgres.WithDatabase(containerDB),
		tcpostgres.WithUsername(containerUser),
		tcpostgres.WithPassword(containerPass),
		testcontainers.WithWaitStrategy(
			wait.ForLog(readyLogLine).
				WithOccurrence(2).
				WithStartupTimeout(startupTimeout),
		),
	)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"start %s container: %w",
			PostgresImage,
			err,
		)
	}

	stop := func() error { return testcontainers.TerminateContainer(c) }

	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, nil, errors.Join(
			fmt.Errorf("connection string: %w", err),
			stop(),
		)
	}

	dialCtx, cancel := context.WithTimeout(ctx, poolDialTimeout)
	defer cancel()

	p, err := pgxpool.New(dialCtx, url)
	if err != nil {
		return nil, nil, errors.Join(err, stop())
	}

	if err := p.Ping(dialCtx); err != nil {
		p.Close()
		return nil, nil, errors.Join(fmt.Errorf("ping: %w", err), stop())
	}

	return p, func() error {
		p.Close()
		return stop()
	}, nil
}

func ContainerDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	p, stop, err := Container()
	if err != nil {
		t.Fatalf("%v", err)
	}

	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("stop container: %v", err)
		}
	})

	return p
}

func ResetTables(ctx context.Context, p *pgxpool.Pool) error {
	query := "TRUNCATE " + strings.Join(
		truncateTables,
		", ",
	) + " RESTART IDENTITY CASCADE"

	if _, err := p.Exec(ctx, query); err != nil {
		return fmt.Errorf("reset: %w", err)
	}

	return nil
}

var uniqueSeq atomic.Int64

func init() {
	uniqueSeq.Store(time.Now().UnixNano() % 100_000_000)
}

func UniqueEmail() string {
	return "u" + strconv.FormatInt(uniqueSeq.Add(1), 10) + "@test.invalid"
}

func UniquePhone() string {
	return fmt.Sprintf("9%09d", uniqueSeq.Add(1)%1_000_000_000)
}

func UniqueLogin(prefix string) string {
	return prefix + "-" + strconv.FormatInt(uniqueSeq.Add(1), 10)
}

func UniqueToken(label string) string {
	return label + "-" + strconv.FormatInt(uniqueSeq.Add(1), 10)
}
