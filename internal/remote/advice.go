package remote

import "fmt"

// Advice is a suggested Moonlight configuration.
type Advice struct {
	Playable    bool     `json:"playable"`
	Resolution  string   `json:"resolution"`
	FPS         int      `json:"fps"`
	BitrateMbps int      `json:"bitrate_mbps"`
	Notes       []string `json:"notes"`
}

// Advise maps measured link quality to stream settings. The thresholds are
// wens-nogpu's own conservative defaults: the bitrate uses at most 60% of
// measured throughput so the stream survives normal fluctuations.
func Advise(r Result) Advice {
	a := Advice{Notes: []string{}}
	usable := r.ThroughputMbps * 0.6
	tiers := []struct {
		minMbps float64
		res     string
		fps     int
		maxRate int
	}{
		{60, "1920x1080", 60, 50},
		{30, "1920x1080", 60, 20},
		{15, "1280x720", 60, 10},
		{8, "1280x720", 30, 5},
	}
	for _, t := range tiers {
		if usable >= t.minMbps*0.6 {
			a.Playable = true
			a.Resolution, a.FPS = t.res, t.fps
			a.BitrateMbps = t.maxRate
			if lim := int(usable); lim < a.BitrateMbps {
				a.BitrateMbps = lim
			}
			break
		}
	}
	if !a.Playable {
		a.Notes = append(a.Notes, fmt.Sprintf("only %.1f Mbps host-to-client: too slow for game streaming; use Ethernet or 5 GHz Wi-Fi", r.ThroughputMbps))
		return a
	}
	switch {
	case r.RTTMedianMs > 40:
		a.Playable = false
		a.Notes = append(a.Notes, fmt.Sprintf("median latency %.1f ms is too high for interactive games", r.RTTMedianMs))
	case r.RTTMedianMs > 15:
		a.Notes = append(a.Notes, fmt.Sprintf("median latency %.1f ms: fine for slow-paced games, noticeable in shooters", r.RTTMedianMs))
	}
	if r.JitterMs > 5 {
		a.Notes = append(a.Notes, fmt.Sprintf("jitter %.1f ms: expect stutter; prefer Ethernet or move closer to the router", r.JitterMs))
	}
	if r.RTTP95Ms > 3*r.RTTMedianMs && r.RTTP95Ms > 10 {
		a.Notes = append(a.Notes, fmt.Sprintf("latency spikes (p95 %.1f ms): Wi-Fi interference or background downloads", r.RTTP95Ms))
	}
	return a
}
