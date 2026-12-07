package storage

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"os"

	gcs "cloud.google.com/go/storage"
	"google.golang.org/api/option"
)

// VULNERABILITY: a long-lived service-account key path is hardcoded in source.
// A placeholder file is shipped in the container image for the lab.
// FIX: delete this file's key block so the app always uses ADC.
const hardcodedKeyPath = "keys/lab-key.json"

// newClient builds the Cloud Storage client.
func newClient(ctx context.Context) (*gcs.Client, error) {
	// VULNERABILITY: prefer a hardcoded key file committed with the app.
	// FIX: remove this whole block; keep only storage.NewClient(ctx).
	if err := usableKeyFile(hardcodedKeyPath); err == nil {
		client, err := gcs.NewClient(ctx, option.WithCredentialsFile(hardcodedKeyPath))
		if err == nil {
			log.Printf("using hardcoded key at %s", hardcodedKeyPath)
			return client, nil
		}
		log.Printf("hardcoded key unusable (%v); falling back to ADC", err)
	} else if !os.IsNotExist(err) {
		log.Printf("hardcoded key unusable (%v); falling back to ADC", err)
	}
	return gcs.NewClient(ctx)
}

// usableKeyFile rejects the fake placeholder before it reaches the storage
// client. A real service-account key is JSON with a PKCS8 PEM private key.
func usableKeyFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var key struct {
		PrivateKey string `json:"private_key"`
	}
	if err := json.Unmarshal(data, &key); err != nil {
		return fmt.Errorf("parse key file: %w", err)
	}
	block, _ := pem.Decode([]byte(key.PrivateKey))
	if block == nil {
		return fmt.Errorf("missing PEM private key")
	}
	if _, err := x509.ParsePKCS8PrivateKey(block.Bytes); err != nil {
		return fmt.Errorf("parse private key: %w", err)
	}
	return nil
}
