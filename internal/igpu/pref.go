package igpu

import (
	"fmt"
	"strings"
)

// GPU preference values used by Windows Settings > System > Display > Graphics,
// stored per executable under HKCU\Software\Microsoft\DirectX\UserGpuPreferences.
const (
	PrefDefault      = 0 // let Windows decide
	PrefPowerSaving  = 1 // usually the integrated GPU
	PrefHighPerform  = 2 // usually the discrete GPU
	PrefRemove       = -1
	UserGpuPrefsKey  = `HKCU\Software\Microsoft\DirectX\UserGpuPreferences`
	gpuPreferenceKey = "GpuPreference"
)

// ParsePref converts a CLI value to a preference.
func ParsePref(s string) (int, error) {
	switch strings.ToLower(s) {
	case "power", "integrated", "igpu":
		return PrefPowerSaving, nil
	case "high", "discrete", "dgpu":
		return PrefHighPerform, nil
	case "auto":
		return PrefDefault, nil
	case "default", "remove":
		return PrefRemove, nil
	}
	return 0, fmt.Errorf("unknown gpu preference %q (use power, high, auto or default)", s)
}

// MergePref sets or removes GpuPreference in a "Key=Value;Key=Value;" string,
// keeping every other setting Windows stores in the same value (for example
// SwapEffectUpgradeEnable).
func MergePref(existing string, pref int) string {
	var parts []string
	for _, kv := range strings.Split(existing, ";") {
		kv = strings.TrimSpace(kv)
		if kv == "" {
			continue
		}
		if k, _, _ := strings.Cut(kv, "="); strings.EqualFold(k, gpuPreferenceKey) {
			continue
		}
		parts = append(parts, kv)
	}
	if pref >= 0 {
		parts = append([]string{fmt.Sprintf("%s=%d", gpuPreferenceKey, pref)}, parts...)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ";") + ";"
}

// ParseRegQuery extracts the REG_SZ data for one value from `reg query /v` output.
func ParseRegQuery(out, valueName string) (string, bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		i := strings.Index(line, "REG_SZ")
		if i < 0 {
			continue
		}
		name := strings.TrimSpace(line[:i])
		if !strings.EqualFold(name, valueName) {
			continue
		}
		return strings.TrimSpace(line[i+len("REG_SZ"):]), true
	}
	return "", false
}

// PrefName describes a stored GpuPreference value.
func PrefName(data string) string {
	for _, kv := range strings.Split(data, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(kv), "=")
		if strings.EqualFold(k, gpuPreferenceKey) {
			switch v {
			case "0":
				return "auto"
			case "1":
				return "power"
			case "2":
				return "high"
			}
			return "unknown(" + v + ")"
		}
	}
	return "default"
}
