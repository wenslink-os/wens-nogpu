//go:build !windows

package profile

import (
	"context"
	"errors"
)

// ErrUnsupportedOS is returned by Collect on non-Windows systems.
var ErrUnsupportedOS = errors.New("hardware profiling is implemented for Windows only")

// Collect is only implemented on Windows.
func Collect(ctx context.Context, tool string) (*Profile, error) { return nil, ErrUnsupportedOS }
