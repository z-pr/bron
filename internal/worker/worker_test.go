package worker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunnerRunsImmediatelyAndRepeats(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var count atomic.Int32
	done := make(chan struct{})

	wait := New(Job{
		Name:     "repeat",
		Interval: 10 * time.Millisecond,
		Run: func(context.Context) (int64, error) {
			if count.Add(1) == 3 {
				close(done)
			}
			return 0, nil
		},
	}).Start(ctx)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("expected at least 3 runs, got %d", count.Load())
	}

	cancel()
	wait()

	afterStop := count.Load()
	time.Sleep(30 * time.Millisecond)
	if got := count.Load(); got != afterStop {
		t.Fatalf("job continued running after wait(): %d -> %d", afterStop, got)
	}
}

func TestRunnerContinuesAfterError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var count atomic.Int32
	done := make(chan struct{})

	wait := New(Job{
		Name:     "flaky",
		Interval: 10 * time.Millisecond,
		Run: func(context.Context) (int64, error) {
			n := count.Add(1)
			if n == 1 {
				return 0, errors.New("boom")
			}
			if n == 2 {
				close(done)
			}
			return 1, nil
		},
	}).Start(ctx)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("expected recovery after error, got %d runs", count.Load())
	}

	cancel()
	wait()
}

func TestRunnerEnforcesJobTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	wait := New(Job{
		Name:     "slow",
		Interval: time.Hour,
		Timeout:  15 * time.Millisecond,
		Run: func(jobCtx context.Context) (int64, error) {
			<-jobCtx.Done()
			errCh <- jobCtx.Err()
			return 0, jobCtx.Err()
		},
	}).Start(ctx)

	select {
	case err := <-errCh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for job context deadline")
	}

	cancel()
	wait()
}

func TestRunnerSkipsInvalidJobs(t *testing.T) {
	wait := New(
		Job{Name: "zero_interval", Interval: 0, Run: func(context.Context) (int64, error) { return 0, nil }},
		Job{Name: "nil_run", Interval: time.Millisecond, Run: nil},
	).Start(context.Background())

	done := make(chan struct{})
	go func() {
		wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("wait() blocked for invalid jobs")
	}
}

func TestJobConstructors(t *testing.T) {
	ctx := context.Background()

	var gotRetention time.Duration
	jobs := []Job{
		CompleteExpiredHotelBookings(func(context.Context) (int64, error) { return 1, nil }),
		DeleteExpiredSessions(func(_ context.Context, d time.Duration) (int64, error) {
			gotRetention = d
			return 2, nil
		}),
		RevokeExpiredActivationLinks(func(context.Context) (int64, error) { return 3, nil }),
		PurgeExpiredUsers(func(context.Context) (int64, error) { return 4, nil }),
	}

	wantNames := []string{
		"complete_expired_hotel_bookings",
		"delete_expired_sessions",
		"revoke_expired_activation_links",
		"purge_expired_users",
	}

	for i, j := range jobs {
		if j.Name != wantNames[i] {
			t.Errorf("job[%d].Name = %q, want %q", i, j.Name, wantNames[i])
		}
		if j.Interval <= 0 || j.Timeout <= 0 {
			t.Errorf("job[%d] invalid interval/timeout: %v / %v", i, j.Interval, j.Timeout)
		}
		n, err := j.Run(ctx)
		if err != nil || n != int64(i+1) {
			t.Errorf("job[%d].Run() = (%d, %v), want (%d, nil)", i, n, err, i+1)
		}
	}

	if gotRetention != sessionRetention {
		t.Errorf("retention = %v, want %v", gotRetention, sessionRetention)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Error("DeleteExpiredSessions(nil) should panic")
			}
		}()
		DeleteExpiredSessions(nil)
	}()
}
