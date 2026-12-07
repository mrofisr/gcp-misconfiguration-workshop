// Package storage defines the object-store boundary used by the portal.
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound is returned when an object does not exist in the bucket.
var ErrNotFound = errors.New("object not found")

// Object is the portal's view of one Cloud Storage object.
type Object struct {
	Name        string
	Size        int64
	Updated     time.Time
	ContentType string
}

// ObjectStore is the small surface the portal needs from Cloud Storage.
type ObjectStore interface {
	List(ctx context.Context) ([]Object, error)
	Stat(ctx context.Context, name string) (Object, error)
	Read(ctx context.Context, name string) (io.ReadCloser, Object, error)
	Write(ctx context.Context, name string, r io.Reader, contentType string) error
	Delete(ctx context.Context, name string) error
}
