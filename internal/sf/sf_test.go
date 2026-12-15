package sf

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoOneFCall(t *testing.T) {
	t.Parallel()

	g := Group[int, string]{}

	var calls, arrived atomic.Uint32
	var wg sync.WaitGroup

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	for range 30 {
		wg.Go(func() {
			arrived.Add(1)
			v, err := g.Do(ctx, 1, func() (string, error) {
				calls.Add(1)

				for arrived.Load() < 30 {
					runtime.Gosched()
				}
				time.Sleep(100 * time.Millisecond)

				return "test_data", nil
			})
			if err != nil {
				t.Errorf("Do: %v", err)
				return
			}

			if v != "test_data" {
				t.Errorf("want %q, got %q", "test_data", v)
			}
		})
	}

	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("f called %d times, want 1", calls.Load())
	}
}

func TestDoReadersCtxCancel(t *testing.T) {
	t.Parallel()

	g := Group[int, string]{}

	var wg sync.WaitGroup

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	for range 30 {
		wg.Go(func() {
			leader := false

			v, err := g.Do(ctx, 1, func() (string, error) {
				leader = true

				time.Sleep(200 * time.Millisecond)

				return "test_data", nil
			})

			if leader {
				if err != nil || v != "test_data" {
					t.Errorf("leader: v=%q err=%v, want test_data, nil", v, err)
				}
				return
			}

			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("waiter: err=%v, want context.DeadlineExceeded", err)
			}
		})
	}

	wg.Wait()
}

func TestDoFPanicked(t *testing.T) {
	t.Parallel()

	g := Group[int, string]{}

	var wg sync.WaitGroup

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	for range 30 {
		wg.Go(func() {
			_, err := g.Do(ctx, 1, func() (string, error) {
				panic("some panic data...")
			})

			if err == nil {
				t.Errorf("Do should fail with panic err")
				return
			}

			if !errors.Is(err, ErrFPanicked) {
				t.Errorf("err=%v, want %v", err, ErrFPanicked)
			}
		})
	}

	wg.Wait()
}

func TestForget(t *testing.T) {
	t.Parallel()

	g := Group[int, string]{}

	var calls atomic.Uint32
	var wg sync.WaitGroup

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	started1 := make(chan struct{})
	release1 := make(chan struct{})
	done := make(chan struct{})
	started2 := make(chan struct{})
	release2 := make(chan struct{})

	wg.Go(func() {
		defer close(done)
		v, err := g.Do(ctx, 1, func() (string, error) {
			calls.Add(1)
			close(started1)
			<-release1
			return "old", nil
		})

		if err != nil || v != "old" {
			t.Errorf("first=%v, err=%v", v, err)
		}
	})

	<-started1
	g.Forget(1)

	wg.Go(func() {
		v, err := g.Do(ctx, 1, func() (string, error) {
			calls.Add(1)
			close(started2)
			<-release2
			return "new", nil
		})

		if err != nil || v != "new" {
			t.Errorf("second=%v, err=%v", v, err)
		}
	})

	<-started2
	close(release1)
	<-done

	wg.Go(func() {
		v, err := g.Do(ctx, 1, func() (string, error) {
			calls.Add(1)
			return "third", nil
		})

		if err != nil || v != "new" {
			t.Errorf("third=%v, err=%v", v, err)
		}
	})

	time.Sleep(200 * time.Millisecond)
	close(release2)
	wg.Wait()

	if calls.Load() != 2 {
		t.Fatalf("f called %d times, want 2", calls.Load())
	}
}

func TestDoDistinctKeys(t *testing.T) {
	t.Parallel()

	g := Group[int, string]{}

	var wg sync.WaitGroup

	started1 := make(chan struct{})
	started2 := make(chan struct{})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	wg.Go(func() {
		v, err := g.Do(ctx, 1, func() (string, error) {
			close(started1)
			<-started2
			return "one", nil
		})

		if err != nil || v != "one" {
			t.Errorf("key 1: v=%v, err=%v", v, err)
			return
		}
	})

	wg.Go(func() {
		v, err := g.Do(ctx, 2, func() (string, error) {
			close(started2)
			<-started1
			return "two", nil
		})

		if err != nil || v != "two" {
			t.Errorf("key 2: v=%v, err=%v", v, err)
			return
		}
	})

	wg.Wait()
}
