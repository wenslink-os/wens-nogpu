//go:build amd64

package cpuinfo

import "strings"

func cpuid(eaxArg, ecxArg uint32) (eax, ebx, ecx, edx uint32)
func xgetbv() (eax, edx uint32)

func bit(v uint32, n uint) bool { return v&(1<<n) != 0 }

func regBytes(regs ...uint32) []byte {
	out := make([]byte, 0, 4*len(regs))
	for _, r := range regs {
		out = append(out, byte(r), byte(r>>8), byte(r>>16), byte(r>>24))
	}
	return out
}

// Detect queries CPUID and XGETBV. OS support for AVX and AVX-512 register
// state is checked through XCR0, so a feature is reported only when the
// operating system can actually use it.
func Detect() Info {
	maxLeaf, b, c, d := cpuid(0, 0)
	info := Info{Supported: true, Vendor: string(regBytes(b, d, c)), ISA: []string{}}

	var avxOS, avx512OS bool
	if maxLeaf >= 1 {
		_, _, c1, d1 := cpuid(1, 0)
		if bit(c1, 27) { // OSXSAVE
			xcr0, _ := xgetbv()
			avxOS = xcr0&0x6 == 0x6
			avx512OS = avxOS && xcr0&0xE0 == 0xE0
		}
		add := func(ok bool, name string) {
			if ok {
				info.ISA = append(info.ISA, name)
			}
		}
		add(bit(d1, 26), "SSE2")
		add(bit(c1, 0), "SSE3")
		add(bit(c1, 9), "SSSE3")
		add(bit(c1, 19), "SSE4.1")
		add(bit(c1, 20), "SSE4.2")
		add(bit(c1, 28) && avxOS, "AVX")
		add(bit(c1, 12) && avxOS, "FMA")
		add(bit(c1, 29), "F16C")
		if maxLeaf >= 7 {
			_, b7, _, d7 := cpuid(7, 0)
			add(bit(b7, 5) && avxOS, "AVX2")
			add(bit(b7, 16) && avx512OS, "AVX512F")
			add(bit(b7, 30) && avx512OS, "AVX512BW")
			add(bit(b7, 31) && avx512OS, "AVX512VL")
			info.Hybrid = bit(d7, 15)
			a71, _, _, _ := cpuid(7, 1)
			add(bit(a71, 4) && avxOS, "AVX-VNNI")
		}
	}

	if maxExt, _, _, _ := cpuid(0x80000000, 0); maxExt >= 0x80000004 {
		var raw []byte
		for leaf := uint32(0x80000002); leaf <= 0x80000004; leaf++ {
			a, b, c, d := cpuid(leaf, 0)
			raw = append(raw, regBytes(a, b, c, d)...)
		}
		info.Brand = strings.TrimSpace(strings.TrimRight(string(raw), "\x00"))
	}
	return info
}
