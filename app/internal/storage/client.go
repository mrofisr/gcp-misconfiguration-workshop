package storage

import (
	"context"

	gcs "cloud.google.com/go/storage"
)

// newClient builds the Cloud Storage client. It never reads a key file:
//   - On Cloud Run it signs in as the service's runtime identity through
//     Application Default Credentials.
//   - Locally, STORAGE_EMULATOR_HOST points the client at the emulator, which
//     needs no credentials at all.
func newClient(ctx context.Context) (*gcs.Client, error) {
	return gcs.NewClient(ctx)
}
