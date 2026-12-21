package remote

import (
	"context"
	"net"
	"strconv"
	"time"
)

// Sunshine ports (documented by LizardByte/Sunshine and moonlight-stream).
var SunshinePorts = []struct {
	Port  int
	Proto string
	Use   string
}{
	{47984, "tcp", "HTTPS pairing/control"},
	{47989, "tcp", "HTTP pairing"},
	{47990, "tcp", "Web UI (https://localhost:47990)"},
	{48010, "tcp", "RTSP"},
}

// PortStatus reports whether a local TCP port accepts connections.
type PortStatus struct {
	Port  int    `json:"port"`
	Use   string `json:"use"`
	Open  bool   `json:"open"`
	Proto string `json:"proto"`
}

// CheckLocalPorts probes Sunshine's TCP ports on host (normally 127.0.0.1).
func CheckLocalPorts(ctx context.Context, host string) []PortStatus {
	var out []PortStatus
	d := net.Dialer{Timeout: 700 * time.Millisecond}
	for _, p := range SunshinePorts {
		st := PortStatus{Port: p.Port, Use: p.Use, Proto: p.Proto}
		if c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(p.Port))); err == nil {
			st.Open = true
			c.Close()
		}
		out = append(out, st)
	}
	return out
}

// LocalIPv4 lists the machine's non-loopback IPv4 addresses (what the client
// should connect to).
func LocalIPv4() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() {
				ips = append(ips, ifc.Name+" "+ipn.IP.String())
			}
		}
	}
	return ips
}
