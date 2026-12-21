// Package cpuinfo reports CPU vendor, brand, instruction-set features and
// hybrid-core topology using the CPUID instruction.
package cpuinfo

// Info is the result of CPU feature detection.
type Info struct {
	Supported bool     `json:"cpuid_supported"`
	Vendor    string   `json:"vendor"`
	Brand     string   `json:"brand"`
	ISA       []string `json:"isa"`
	Hybrid    bool     `json:"hybrid"`
}

// Has reports whether the named ISA feature was detected.
func (i Info) Has(feature string) bool {
	for _, f := range i.ISA {
		if f == feature {
			return true
		}
	}
	return false
}
