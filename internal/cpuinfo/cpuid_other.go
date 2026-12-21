//go:build !amd64

package cpuinfo

// Detect returns Supported=false on architectures without x86 CPUID.
func Detect() Info { return Info{Supported: false, ISA: []string{}} }
