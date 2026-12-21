package remote

import (
	"fmt"
	"net"
	"strings"
)

// MagicPacket builds a Wake-on-LAN packet: 6 x 0xFF followed by the MAC 16 times.
func MagicPacket(mac string) ([]byte, error) {
	clean := strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.TrimSpace(mac))
	hw, err := net.ParseMAC(insertColons(clean))
	if err != nil || len(hw) != 6 {
		return nil, fmt.Errorf("invalid MAC address %q", mac)
	}
	p := make([]byte, 0, 102)
	for i := 0; i < 6; i++ {
		p = append(p, 0xFF)
	}
	for i := 0; i < 16; i++ {
		p = append(p, hw...)
	}
	return p, nil
}

func insertColons(hex12 string) string {
	if len(hex12) != 12 {
		return hex12
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(hex12[i : i+2])
	}
	return b.String()
}

// Wake broadcasts the magic packet for mac to broadcast:9 (UDP).
func Wake(mac, broadcast string) error {
	p, err := MagicPacket(mac)
	if err != nil {
		return err
	}
	if broadcast == "" {
		broadcast = "255.255.255.255"
	}
	conn, err := net.Dial("udp", net.JoinHostPort(broadcast, "9"))
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write(p)
	return err
}
