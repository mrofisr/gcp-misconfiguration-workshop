package storage

import (
	"context"
	"errors"
	"io"
	"time"

	gcs "cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
)

// GCSStore implements ObjectStore with a Cloud Storage client.
type GCSStore struct {
	client *gcs.Client
	bucket string
}

// NewGCSStore creates a store for the lab bucket.
func NewGCSStore(ctx context.Context, bucket string) (*GCSStore, error) {
	client, err := newClient(ctx)
	if err != nil {
		return nil, err
	}
	return &GCSStore{client: client, bucket: bucket}, nil
}

// Close releases the underlying Cloud Storage client.
func (s *GCSStore) Close() error {
	return s.client.Close()
}

// List returns every object in the bucket.
func (s *GCSStore) List(ctx context.Context) ([]Object, error) {
	it := s.client.Bucket(s.bucket).Objects(ctx, nil)
	objects := make([]Object, 0, 16)
	for {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		objects = append(objects, objectFromAttrs(attrs))
	}
	return objects, nil
}

// Stat returns one object's metadata.
func (s *GCSStore) Stat(ctx context.Context, name string) (Object, error) {
	attrs, err := s.client.Bucket(s.bucket).Object(name).Attrs(ctx)
	if errors.Is(err, gcs.ErrObjectNotExist) {
		return Object{}, ErrNotFound
	}
	if err != nil {
		return Object{}, err
	}
	return objectFromAttrs(attrs), nil
}

// Read opens one object and returns its reader and metadata.
func (s *GCSStore) Read(ctx context.Context, name string) (io.ReadCloser, Object, error) {
	reader, err := s.client.Bucket(s.bucket).Object(name).NewReader(ctx)
	if errors.Is(err, gcs.ErrObjectNotExist) {
		return nil, Object{}, ErrNotFound
	}
	if err != nil {
		return nil, Object{}, err
	}
	return reader, Object{
		Name:        name,
		Size:        reader.Attrs.Size,
		Updated:     reader.Attrs.LastModified,
		ContentType: reader.Attrs.ContentType,
	}, nil
}

// Write stores an object with the supplied content type.
func (s *GCSStore) Write(ctx context.Context, name string, r io.Reader, contentType string) error {
	writer := s.client.Bucket(s.bucket).Object(name).NewWriter(ctx)
	writer.ContentType = contentType
	if _, err := io.Copy(writer, r); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

// Delete removes one object.
func (s *GCSStore) Delete(ctx context.Context, name string) error {
	err := s.client.Bucket(s.bucket).Object(name).Delete(ctx)
	if errors.Is(err, gcs.ErrObjectNotExist) {
		return ErrNotFound
	}
	return err
}

func objectFromAttrs(attrs *gcs.ObjectAttrs) Object {
	updated := attrs.Updated
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	return Object{
		Name:        attrs.Name,
		Size:        attrs.Size,
		Updated:     updated,
		ContentType: attrs.ContentType,
	}
}
