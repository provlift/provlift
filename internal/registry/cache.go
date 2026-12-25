package registry

import (
	"context"
	"sync"
)

type lookup[T any] struct {
	done        chan struct{}
	value       T
	err         error
	interrupted bool
}

// lookupCache shares in-flight requests and retains their results for one
// client. An interrupted caller must not cache a failure for other callers.
type lookupCache[T any] struct {
	mu      sync.Mutex
	entries map[string]*lookup[T]
}

func (c *lookupCache[T]) get(ctx context.Context, key string, load func() (T, error)) (T, error) {
	var zero T
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		c.mu.Lock()
		entry, waiting := c.entries[key]
		if !waiting {
			entry = &lookup[T]{done: make(chan struct{})}
			if c.entries == nil {
				c.entries = make(map[string]*lookup[T])
			}
			c.entries[key] = entry
		}
		c.mu.Unlock()

		if waiting {
			select {
			case <-ctx.Done():
				return zero, ctx.Err()
			case <-entry.done:
				if entry.interrupted {
					continue
				}
				return entry.value, entry.err
			}
		}

		entry.value, entry.err = load()
		c.mu.Lock()
		if entry.err != nil && ctx.Err() != nil {
			entry.interrupted = true
			delete(c.entries, key)
		}
		close(entry.done)
		c.mu.Unlock()
		return entry.value, entry.err
	}
}
