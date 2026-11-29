package storage

import (
	"context"
	"io"
	"testing"
)

type testObjectStore struct{}

func (testObjectStore) Put(context.Context, string, io.Reader, int64, string) error { return nil }
func (testObjectStore) Get(context.Context, string) (Object, error)                 { return Object{}, nil }
func (testObjectStore) Delete(context.Context, string) error                        { return nil }

func TestObjectStoreContext(t *testing.T) {
	ctx := WithObjectStore(context.Background(), testObjectStore{})
	store, ok := FromContext(ctx)
	if !ok || store == nil {
		t.Fatal("object store was not retrievable from request context")
	}

	ctx = WithObjectStore(context.Background(), nil)
	if _, ok := FromContext(ctx); ok {
		t.Fatal("nil object store should not be present in context")
	}
}
