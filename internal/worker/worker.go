// Package worker
package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const defaultTimeout = 30 * time.Second

const fnIsNil = "JobFunc is nil"

type (
	JobRunFunc    func(context.Context) (int64, error)
	JobRunFuncDur func(context.Context, time.Duration) (int64, error)
)

type Job struct {
	Run JobRunFunc

	Name string

	Interval time.Duration
	Timeout  time.Duration
}

type Runner struct {
	jobs []Job
}

func New(jobs ...Job) Runner {
	return Runner{jobs: jobs}
}

func (r Runner) Start(ctx context.Context) func() {
	var wg sync.WaitGroup

	for _, job := range r.jobs {
		if job.Interval <= 0 || job.Run == nil {
			continue
		}

		wg.Go(func() {
			r.loop(ctx, job)
		})
	}

	return wg.Wait
}

func (r Runner) loop(ctx context.Context, job Job) {
	r.exec(ctx, job)

	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.exec(ctx, job)
		}
	}
}

func (r Runner) exec(ctx context.Context, job Job) {
	timeout := job.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	jobCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	affected, err := job.Run(jobCtx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}

		slog.Error("worker job failed", "job", job.Name, "err", err)
		return
	}

	if affected > 0 {
		slog.Info("worker job completed", "job", job.Name, "affected", affected)
	}
}
