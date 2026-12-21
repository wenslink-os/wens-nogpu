// Package igpu implements the iGPU Boost lane (Master Plan v3.0, Lane A):
// driver health, power plan switching and per-app GPU preference.
package igpu

import (
	"fmt"
	"regexp"
	"strings"
)

// Well-known Windows power scheme GUIDs.
const (
	SchemeBalanced        = "381b4222-f694-41f0-9685-ff5bb260df2e"
	SchemeHighPerformance = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"
	SchemeUltimate        = "e9a42b02-d5df-448d-aa00-03f14749eb61"
)

// Scheme is one power scheme reported by powercfg.
type Scheme struct {
	GUID   string `json:"guid"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

var schemeLine = regexp.MustCompile(`(?i)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\s*\(([^)]*)\)\s*(\*)?`)

// ParseSchemes parses `powercfg /list` (or /getactivescheme) output. The
// GUID-and-parentheses layout is the same in every Windows display language.
func ParseSchemes(out string) []Scheme {
	var res []Scheme
	for _, line := range strings.Split(out, "\n") {
		m := schemeLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		res = append(res, Scheme{GUID: strings.ToLower(m[1]), Name: strings.TrimSpace(m[2]), Active: m[3] == "*"})
	}
	return res
}

// PickPerformance returns the best available performance scheme.
func PickPerformance(schemes []Scheme) (Scheme, error) {
	for _, want := range []string{SchemeUltimate, SchemeHighPerformance} {
		for _, s := range schemes {
			if s.GUID == want {
				return s, nil
			}
		}
	}
	return Scheme{}, fmt.Errorf("no High performance power plan is available on this PC (common on Modern Standby laptops); use Settings > System > Power > Power mode > Best performance instead")
}

// FindScheme returns the scheme with guid.
func FindScheme(schemes []Scheme, guid string) (Scheme, bool) {
	for _, s := range schemes {
		if s.GUID == strings.ToLower(guid) {
			return s, true
		}
	}
	return Scheme{}, false
}
