package igpu

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DriverRow is one adapter from the driver-date PowerShell query.
type DriverRow struct{ Name, Date, Resolution string }

// ParseDriverJSON parses ConvertTo-Json output (one object or an array),
// ignoring any text PowerShell printed before the JSON.
func ParseDriverJSON(out string) ([]DriverRow, error) {
	i := strings.IndexAny(out, "[{")
	if i < 0 {
		return nil, fmt.Errorf("parse driver dates: no JSON in output %q", strings.TrimSpace(out))
	}
	body := strings.TrimSpace(out[i:])
	if strings.HasPrefix(body, "{") {
		body = "[" + body + "]"
	}
	var rows []DriverRow
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		return nil, fmt.Errorf("parse driver dates: %w", err)
	}
	return rows, nil
}

// DriverInfo is one display adapter's driver health.
type DriverInfo struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Version    string `json:"driver_version"`
	Date       string `json:"driver_date"`
	AgeDays    int    `json:"driver_age_days"`
	Status     string `json:"status"`
	Resolution string `json:"current_resolution"`
	Advice     string `json:"advice"`
}

// Assess fills AgeDays and Advice. date is YYYY-MM-DD or empty.
func Assess(d DriverInfo, now time.Time) DriverInfo {
	switch d.Type {
	case "no_driver":
		d.Advice = "no vendor driver: install the official Intel/AMD/NVIDIA driver; games will not use the GPU until then"
		return d
	case "software", "virtual":
		d.Advice = "not a physical GPU"
		return d
	}
	if t, err := time.Parse("2006-01-02", d.Date); err == nil {
		d.AgeDays = int(now.Sub(t).Hours() / 24)
		switch {
		case d.AgeDays > 730:
			d.Advice = fmt.Sprintf("driver is %d days old: update it from the GPU vendor's site (large game fixes ship in drivers)", d.AgeDays)
		case d.AgeDays > 365:
			d.Advice = fmt.Sprintf("driver is %d days old: consider updating from the GPU vendor's site", d.AgeDays)
		default:
			d.Advice = "ok"
		}
	} else {
		d.Advice = "driver date unknown"
	}
	return d
}
