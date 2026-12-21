// Package remote implements the Remote GPU lane (Master Plan v3.0, Lane C):
// network quality measurement between a GPU host and a low-spec client,
// stream-settings advice for Moonlight, Wake-on-LAN, and host checks.
package remote

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"time"
)

// DefaultPort is outside Sunshine's 47984-48010 range.
const DefaultPort = 47900

const (
	cmdPing     = 'P'
	cmdDownload = 'D'
	maxDLSecs   = 30
)

// Serve answers ping and download requests until ctx is cancelled.
func Serve(ctx context.Context, addr string, logf func(string, ...any)) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); ln.Close() }()
	logf("listening on %s (stop with Ctrl+C)", ln.Addr())
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go handle(c, logf)
	}
}

func handle(c net.Conn, logf func(string, ...any)) {
	defer c.Close()
	if tc, ok := c.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
	}
	buf := make([]byte, 9)
	for {
		c.SetReadDeadline(time.Now().Add(60 * time.Second))
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			return
		}
		switch buf[0] {
		case cmdPing:
			if _, err := io.ReadFull(c, buf[1:9]); err != nil {
				return
			}
			if _, err := c.Write(buf[:9]); err != nil {
				return
			}
		case cmdDownload:
			if _, err := io.ReadFull(c, buf[1:5]); err != nil {
				return
			}
			secs := binary.BigEndian.Uint32(buf[1:5])
			if secs == 0 || secs > maxDLSecs {
				return
			}
			logf("throughput test from %s for %ds", c.RemoteAddr(), secs)
			chunk := make([]byte, 64<<10)
			end := time.Now().Add(time.Duration(secs) * time.Second)
			c.SetWriteDeadline(end.Add(5 * time.Second))
			for time.Now().Before(end) {
				if _, err := c.Write(chunk); err != nil {
					return
				}
			}
			return
		default:
			return
		}
	}
}

// Result is a measured link between client and host.
type Result struct {
	Host           string  `json:"host"`
	Pings          int     `json:"pings"`
	RTTMinMs       float64 `json:"rtt_min_ms"`
	RTTMedianMs    float64 `json:"rtt_median_ms"`
	RTTP95Ms       float64 `json:"rtt_p95_ms"`
	JitterMs       float64 `json:"jitter_ms"`
	ThroughputMbps float64 `json:"host_to_client_mbps"`
	Advice         Advice  `json:"advice"`
}

func r2(v float64) float64 { return math.Round(v*100) / 100 }

// Measure pings the host n times and then measures host-to-client throughput
// (the direction a game stream flows) for secs seconds.
func Measure(ctx context.Context, addr string, n int, secs int) (Result, error) {
	res := Result{Host: addr}
	if n < 5 || n > 1000 || secs < 1 || secs > maxDLSecs {
		return res, errors.New("pings must be 5-1000 and seconds 1-30")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return res, fmt.Errorf("connect %s: %w (is 'wens-nogpu remote net serve' running on the host and allowed through its firewall?)", addr, err)
	}
	if tc, ok := c.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
	}
	rtts := make([]float64, 0, n)
	buf := make([]byte, 9)
	for i := 0; i < n; i++ {
		if err := ctx.Err(); err != nil {
			c.Close()
			return res, err
		}
		buf[0] = cmdPing
		binary.BigEndian.PutUint64(buf[1:], uint64(i))
		c.SetDeadline(time.Now().Add(3 * time.Second))
		start := time.Now()
		if _, err := c.Write(buf); err != nil {
			c.Close()
			return res, err
		}
		if _, err := io.ReadFull(c, buf); err != nil {
			c.Close()
			return res, err
		}
		if binary.BigEndian.Uint64(buf[1:]) != uint64(i) {
			c.Close()
			return res, errors.New("ping reply out of order")
		}
		rtts = append(rtts, float64(time.Since(start).Microseconds())/1000)
		time.Sleep(20 * time.Millisecond)
	}
	c.Close()
	res.Pings = len(rtts)
	var jsum float64
	for i := 1; i < len(rtts); i++ {
		jsum += math.Abs(rtts[i] - rtts[i-1])
	}
	res.JitterMs = r2(jsum / float64(len(rtts)-1))
	sorted := append([]float64(nil), rtts...)
	sort.Float64s(sorted)
	res.RTTMinMs = r2(sorted[0])
	res.RTTMedianMs = r2(sorted[len(sorted)/2])
	res.RTTP95Ms = r2(sorted[int(math.Ceil(0.95*float64(len(sorted))))-1])

	c, err = d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return res, err
	}
	defer c.Close()
	req := make([]byte, 5)
	req[0] = cmdDownload
	binary.BigEndian.PutUint32(req[1:], uint32(secs))
	if _, err := c.Write(req); err != nil {
		return res, err
	}
	c.SetReadDeadline(time.Now().Add(time.Duration(secs+10) * time.Second))
	start := time.Now()
	n64, err := io.Copy(io.Discard, c)
	elapsed := time.Since(start).Seconds()
	if err != nil && !errors.Is(err, io.EOF) {
		return res, fmt.Errorf("throughput test: %w", err)
	}
	if elapsed > 0 {
		res.ThroughputMbps = r2(float64(n64) * 8 / elapsed / 1e6)
	}
	res.Advice = Advise(res)
	return res, nil
}
