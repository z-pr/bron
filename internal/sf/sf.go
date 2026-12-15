// Package sf
// custom impl of singleflight
package sf

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrFPanicked = errors.New("f func panicked")

type call[V any] struct {
	val  V
	err  error
	done chan struct{}
}

type Group[K comparable, V any] struct {
	m  map[K]*call[V]
	mu sync.Mutex
}

func NewGroup[K comparable, V any]() Group[K, V] {
	return Group[K, V]{}
}

func (g *Group[K, V]) Do(
	ctx context.Context,
	key K,
	f func() (V, error),
) (v V, err error) {
	g.mu.Lock()

	if g.m == nil {
		g.m = make(map[K]*call[V])
	}

	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return v, ctx.Err()
		case <-c.done:
			return c.val, c.err
		}
	}

	c := &call[V]{done: make(chan struct{})}
	g.m[key] = c
	g.mu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: %v", ErrFPanicked, r)
			c.err = err
		}

		c.val, c.err = v, err

		g.mu.Lock()
		if g.m[key] == c {
			delete(g.m, key)
		}
		close(c.done)
		g.mu.Unlock()
	}()

	v, err = f()
	return v, err
}

func (g *Group[K, _]) Forget(key K) {
	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
}
