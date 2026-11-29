package storage

import (
	"context"
	"io"
)

// Object is a privately stored object returned by an ObjectStore.
type Object struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// ObjectStore provides private object operations for backend services.
type ObjectStore interface {
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (Object, error)
	Delete(ctx context.Context, key string) error
}

type contextKey struct{}

// WithObjectStore attaches the initialized object store to a request context.
func WithObjectStore(ctx context.Context, store ObjectStore) context.Context {
	if store == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, store)
}

// FromContext retrieves the object store attached during backend startup.
func FromContext(ctx context.Context) (ObjectStore, bool) {
	store, ok := ctx.Value(contextKey{}).(ObjectStore)
	return store, ok && store != nil
}
