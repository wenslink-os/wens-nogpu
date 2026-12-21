package remote

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestServeMeasureLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Serve(ctx, addr, func(string, ...any) {})
	time.Sleep(100 * time.Millisecond)
	r, err := Measure(context.Background(), addr, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Loopback RTT can round to 0.00 ms on Windows, so only ordering is checked.
	if r.Pings != 10 || r.RTTMedianMs < 0 || r.RTTP95Ms < r.RTTMedianMs || r.RTTMinMs > r.RTTMedianMs || r.ThroughputMbps < 100 {
		t.Fatalf("%+v", r)
	}
	if !r.Advice.Playable || r.Advice.Resolution != "1920x1080" {
		t.Fatalf("loopback should be top tier: %+v", r.Advice)
	}
	if _, err := Measure(context.Background(), addr, 1, 1); err == nil {
		t.Fatal("bad args accepted")
	}
}

func TestAdvise(t *testing.T) {
	cases := []struct {
		mbps, rtt, jitter float64
		playable          bool
		res               string
		fps, rate         int
	}{
		{200, 2, 0.5, true, "1920x1080", 60, 50},
		{40, 3, 1, true, "1920x1080", 60, 20},
		{20, 3, 1, true, "1280x720", 60, 10},
		{9, 3, 1, true, "1280x720", 30, 5},
		{3, 3, 1, false, "", 0, 0},
		{200, 60, 1, false, "1920x1080", 60, 50},
	}
	for _, c := range cases {
		a := Advise(Result{ThroughputMbps: c.mbps, RTTMedianMs: c.rtt, RTTP95Ms: c.rtt, JitterMs: c.jitter})
		if a.Playable != c.playable || a.Resolution != c.res || a.FPS != c.fps || a.BitrateMbps != c.rate {
			t.Errorf("%v: %+v", c, a)
		}
	}
	a := Advise(Result{ThroughputMbps: 200, RTTMedianMs: 3, RTTP95Ms: 30, JitterMs: 8})
	if len(a.Notes) != 2 {
		t.Fatalf("expected jitter + spike notes: %v", a.Notes)
	}
}

func TestMagicPacket(t *testing.T) {
	for _, mac := range []string{"AA:BB:CC:DD:EE:FF", "aa-bb-cc-dd-ee-ff", "aabbccddeeff"} {
		p, err := MagicPacket(mac)
		if err != nil || len(p) != 102 || !bytes.Equal(p[:6], []byte{255, 255, 255, 255, 255, 255}) ||
			!bytes.Equal(p[96:], []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}) {
			t.Fatalf("%s: %x %v", mac, p, err)
		}
	}
	if _, err := MagicPacket("xyz"); err == nil {
		t.Fatal("bad mac accepted")
	}
}

func TestCheckLocalPorts(t *testing.T) {
	st := CheckLocalPorts(context.Background(), "127.0.0.1")
	if len(st) != len(SunshinePorts) {
		t.Fatalf("%+v", st)
	}
}
