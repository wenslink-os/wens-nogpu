//go:build !windows

package igpu

import (
	"context"
	"errors"
)

var errWindowsOnly = errors.New("this command is only available on Windows")

func Schemes(ctx context.Context) ([]Scheme, error)                 { return nil, errWindowsOnly }
func Activate(ctx context.Context, guid string) error               { return errWindowsOnly }
func GetPref(ctx context.Context, exe string) (string, error)       { return "", errWindowsOnly }
func SetPref(ctx context.Context, exe, data string) error           { return errWindowsOnly }
func DriverDates(ctx context.Context) (map[string][2]string, error) { return nil, errWindowsOnly }
