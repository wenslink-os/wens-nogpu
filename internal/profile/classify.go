package profile

import (
	"regexp"
	"strings"
)

var (
	venRe         = regexp.MustCompile(`(?i)VEN_([0-9A-F]{4})`)
	intelDiscrete = regexp.MustCompile(`(?i)\barc\(tm\)\s+[ab]\d{3}|\barc\s+[ab]\d{3}|iris\(r\)?\s*xe\s+max`)
	amdIntegrated = regexp.MustCompile(`(?i)radeon\(tm\)\s+graphics\s*$|radeon\s+graphics\s*$|vega\s*\d*\s+graphics|radeon\(tm\)\s+\d{3}m\b|radeon\s+\d{3}m\b|radeon\(tm\)\s+r\d\s+graphics`)
	amdDiscrete   = regexp.MustCompile(`(?i)\brx\s*\d|radeon\s+pro|firepro|instinct|radeon\s+vii|\br9\s+\d|\br7\s+\d{3}\b`)
	vendorByPCIID = map[string]string{"10DE": "NVIDIA", "1002": "AMD", "1022": "AMD", "8086": "Intel", "1414": "Microsoft", "5143": "Qualcomm"}
	twoGiBInBytes = int64(2) << 30
)

func vendorOf(pnp, name string) string {
	if m := venRe.FindStringSubmatch(pnp); m != nil {
		if v, ok := vendorByPCIID[strings.ToUpper(m[1])]; ok {
			return v
		}
	}
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "nvidia"), strings.Contains(n, "geforce"), strings.Contains(n, "quadro"):
		return "NVIDIA"
	case strings.Contains(n, "radeon"), strings.Contains(n, "amd"):
		return "AMD"
	case strings.Contains(n, "intel"):
		return "Intel"
	case strings.Contains(n, "microsoft"):
		return "Microsoft"
	}
	return "Unknown"
}

// classifyGPU returns vendor, type and confidence for a display adapter.
func classifyGPU(name, pnp string, dedicatedBytes int64) (vendor, typ, confidence string) {
	n := strings.ToLower(name)
	upnp := strings.ToUpper(pnp)
	vendor = vendorOf(pnp, name)

	switch {
	case strings.Contains(n, "microsoft basic display"):
		return vendor, "no_driver", "high"
	case strings.Contains(n, "microsoft basic render"), vendor == "Microsoft":
		return vendor, "software", "high"
	case strings.HasPrefix(upnp, "ROOT\\"), strings.HasPrefix(upnp, "SWD\\"):
		return vendor, "virtual", "high"
	}

	switch vendor {
	case "NVIDIA":
		return vendor, "discrete", "high"
	case "Intel":
		if intelDiscrete.MatchString(name) {
			return vendor, "discrete", "high"
		}
		return vendor, "integrated", "high"
	case "AMD":
		if amdIntegrated.MatchString(name) {
			return vendor, "integrated", "high"
		}
		if amdDiscrete.MatchString(name) {
			return vendor, "discrete", "high"
		}
		if dedicatedBytes >= twoGiBInBytes {
			return vendor, "discrete", "low"
		}
		return vendor, "integrated", "low"
	case "Qualcomm":
		return vendor, "integrated", "high"
	}
	return vendor, "unknown", "low"
}

var busByNumber = map[string]string{
	"0": "Unknown", "1": "SCSI", "2": "ATAPI", "3": "ATA", "4": "1394", "5": "SSA",
	"6": "Fibre Channel", "7": "USB", "8": "RAID", "9": "iSCSI", "10": "SAS",
	"11": "SATA", "12": "SD", "13": "MMC", "14": "Virtual", "15": "File Backed Virtual",
	"16": "Storage Spaces", "17": "NVMe", "18": "SCM", "19": "UFS",
}

var mediaByNumber = map[string]string{"0": "Unspecified", "3": "HDD", "4": "SSD", "5": "SCM"}

func normalizeBus(v string) string {
	if s, ok := busByNumber[v]; ok {
		return s
	}
	if v == "" {
		return "Unknown"
	}
	return v
}

// normalizeMedia returns the media type and how it was determined.
func normalizeMedia(media, bus string) (string, string) {
	m := media
	if s, ok := mediaByNumber[media]; ok {
		m = s
	}
	switch strings.ToUpper(m) {
	case "HDD":
		return "HDD", "reported"
	case "SSD":
		return "SSD", "reported"
	case "SCM":
		return "SCM", "reported"
	}
	if bus == "NVMe" {
		return "SSD", "inferred_from_nvme_bus"
	}
	return "Unknown", "unspecified"
}

func classes(p *Profile) []string {
	out := []string{}
	if !p.Summary.HasDiscreteGPU && p.Summary.HasIntegratedGPU {
		out = append(out, ClassT1)
	}
	if !p.Summary.HasUsableGPU {
		out = append(out, ClassT2)
	}
	if p.SystemDriveMedia == "HDD" {
		out = append(out, ClassT3)
	}
	if p.Memory.TotalMB > 0 && p.Memory.TotalMB <= 8704 {
		out = append(out, ClassT4)
	}
	return out
}
