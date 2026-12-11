// Package objectname validates object names that arrive in requests.
package objectname

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

// MaxBytes is the longest object name the portal accepts.
const MaxBytes = 1024

// ErrInvalid is returned for every rejected name.
var ErrInvalid = errors.New("invalid object name")

// Validate returns the name unchanged when it is safe to pass to storage.
func Validate(name string) (string, error) {
	if name == "" || len(name) > MaxBytes {
		return "", ErrInvalid
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return "", ErrInvalid
	}
	if slices.Contains(strings.Split(name, "/"), "..") {
		return "", ErrInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	return name, nil
}
