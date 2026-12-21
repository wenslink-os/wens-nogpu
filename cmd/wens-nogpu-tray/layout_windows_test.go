//go:build windows

package main

import (
	"testing"
	"unsafe"
)

// The Win32 structs must match the C layout exactly on 64-bit Windows.
func TestStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("sizes checked for 64-bit only")
	}
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"NOTIFYICONDATAW", unsafe.Sizeof(notifyIconDataW{}), 976},
		{"OPENFILENAMEW", unsafe.Sizeof(openFileNameW{}), 152},
		{"JOBOBJECT_BASIC_ACCOUNTING_INFORMATION", unsafe.Sizeof(jobAccounting{}), 48},
		{"WNDCLASSEXW", unsafe.Sizeof(wndClassExW{}), 80},
		{"MSG", unsafe.Sizeof(msg{}), 48},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: size %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestEmbeddedIcon(t *testing.T) {
	if len(iconFile) == 0 {
		t.Fatal("icon not embedded")
	}
}
