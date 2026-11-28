// Command relaybench measures fit's byte relays, the L4 TCP proxy and the
// WebSocket (HTTP/1.1 Upgrade) proxy, which the throughput scenarios of
// fitbench do not reach. It is both sides of the run:
//
//	relaybench backend -echo :9100 -ws :9101 -source :9102 -wssource :9103
//
// serves an echo (each read written back before the next read), the same
// behind a WebSocket handshake answered with 101, a source that writes
// without end to whoever connects, and the same behind a handshake; and
//
//	relaybench echo -addr 127.0.0.1:7000 -conns 200 -size 64 -duration 10s [-ws /ws] [-pid N]
//	relaybench download -addr 127.0.0.1:7000 -conns 16 -duration 10s [-rate 0] [-ws /ws] [-pid N]
//
// load the proxy in front of them: echo sends size bytes and waits for them
// back on each connection, as fast as it can; download reads what the
// source sends, as fast as it can or at -rate bytes a second a connection.
// With -pid, the proxy's CPU (user and system, from /proc/N/stat) and its
// peak resident memory (VmRSS, sampled every 100ms) over the measured
// run are reported too. Each prints one line of key=value pairs.
package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: relaybench backend|echo|download [flags]")
		os.Exit(2)
	}
	mode, args := os.Args[1], os.Args[2:]
	switch mode {
	case "backend":
		backend(args)
	case "echo", "download":
		load(mode, args)
	default:
		fmt.Fprintln(os.Stderr, "unknown mode", mode)
		os.Exit(2)
	}
}

// backend serves the echo, the WebSocket echo and the source.
func backend(args []string) {
	fs := flag.NewFlagSet("backend", flag.ExitOnError)
	echo := fs.String("echo", ":9100", "echo address")
	ws := fs.String("ws", ":9101", "WebSocket echo address")
	source := fs.String("source", ":9102", "source address")
	wsSource := fs.String("wssource", ":9103", "WebSocket source address")
	_ = fs.Parse(args)
	serve := func(addr string, h func(net.Conn)) {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() {
					defer c.Close()
					h(c)
				}()
			}
		}()
	}
	serve(*echo, func(c net.Conn) { echoConn(c, bufio.NewReaderSize(c, 64<<10)) })
	upgrade := func(c net.Conn) (*bufio.Reader, bool) {
		br := bufio.NewReaderSize(c, 64<<10)
		key, err := readHandshake(br)
		if err != nil {
			return nil, false
		}
		h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		_, err = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(h[:])+"\r\n\r\n")
		return br, err == nil
	}
	flood := func(c net.Conn) {
		chunk := make([]byte, 64<<10)
		for {
			if _, err := c.Write(chunk); err != nil {
				return
			}
		}
	}
	serve(*ws, func(c net.Conn) {
		if br, ok := upgrade(c); ok {
			echoConn(c, br)
		}
	})
	serve(*source, flood)
	serve(*wsSource, func(c net.Conn) {
		if _, ok := upgrade(c); ok {
			flood(c)
		}
	})
	select {}
}

// echoConn writes each read back before it reads again.
func echoConn(c net.Conn, r io.Reader) {
	buf := make([]byte, 64<<10)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := c.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// readHandshake reads a request head and returns its Sec-WebSocket-Key.
func readHandshake(br *bufio.Reader) (string, error) {
	key := ""
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return "", err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			return key, nil
		}
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "Sec-WebSocket-Key") {
			key = strings.TrimSpace(value)
		}
	}
}

// load runs echo or download against the proxy.
func load(mode string, args []string) {
	fs := flag.NewFlagSet(mode, flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:7000", "the proxy")
	conns := fs.Int("conns", 100, "connections")
	size := fs.Int("size", 64, "echo: bytes per round trip")
	rate := fs.Int64("rate", 0, "download: bytes a second a connection, 0 for as fast as it can")
	duration := fs.Duration("duration", 10*time.Second, "measured run")
	warmup := fs.Duration("warmup", 2*time.Second, "unmeasured load before it")
	ws := fs.String("ws", "", "a path to upgrade to WebSocket at first")
	pid := fs.Int("pid", 0, "the proxy's pid, for its CPU and memory")
	_ = fs.Parse(args)

	var measuring atomic.Bool
	var stop atomic.Bool
	var ops, bytes, failed atomic.Int64
	lat := make([][]time.Duration, *conns)
	var wg sync.WaitGroup
	ready := make(chan struct{})
	for i := 0; i < *conns; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, br, err := dial(*addr, *ws)
			<-ready
			if err != nil {
				failed.Add(1)
				return
			}
			defer c.Close()
			switch mode {
			case "echo":
				out := make([]byte, *size)
				in := make([]byte, *size)
				var mine []time.Duration
				for !stop.Load() {
					start := time.Now()
					if _, err := c.Write(out); err != nil {
						failed.Add(1)
						break
					}
					if _, err := io.ReadFull(br, in); err != nil {
						failed.Add(1)
						break
					}
					if measuring.Load() {
						ops.Add(1)
						bytes.Add(int64(2 * *size))
						mine = append(mine, time.Since(start))
					}
				}
				lat[i] = mine
			case "download":
				buf := make([]byte, 64<<10)
				start := time.Now()
				var got int64
				for !stop.Load() {
					n, err := br.Read(buf)
					got += int64(n)
					if measuring.Load() {
						bytes.Add(int64(n))
					}
					if err != nil {
						failed.Add(1)
						break
					}
					if *rate > 0 {
						// Read no faster than rate: sleep until the bytes
						// read so far are due.
						due := start.Add(time.Duration(float64(got) / float64(*rate) * float64(time.Second)))
						if d := time.Until(due); d > 0 {
							time.Sleep(d)
						}
					}
				}
			}
		}(i)
	}
	close(ready)
	time.Sleep(*warmup)
	cpu0, _ := procCPU(*pid)
	var peak atomic.Int64
	sampleDone := make(chan struct{})
	go func() {
		defer close(sampleDone)
		for !stop.Load() {
			if rss, err := procRSS(*pid); err == nil && rss > peak.Load() {
				peak.Store(rss)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	measuring.Store(true)
	start := time.Now()
	time.Sleep(*duration)
	measuring.Store(false)
	elapsed := time.Since(start)
	cpu1, _ := procCPU(*pid)
	endRSS, _ := procRSS(*pid)
	stop.Store(true)
	<-sampleDone
	// Connections blocked in a read end when the proxy closes them, or the
	// process exits; do not wait for them past a moment.
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}

	secs := elapsed.Seconds()
	fmt.Printf("mode=%s conns=%d size=%d rate=%d", mode, *conns, *size, *rate)
	if mode == "echo" {
		all := slices.Concat(lat...)
		slices.Sort(all)
		pct := func(p float64) float64 {
			if len(all) == 0 {
				return 0
			}
			return float64(all[min(len(all)-1, int(p*float64(len(all))))].Microseconds())
		}
		fmt.Printf(" ops_per_sec=%.0f p50_us=%.0f p99_us=%.0f p999_us=%.0f", float64(ops.Load())/secs, pct(0.50), pct(0.99), pct(0.999))
	}
	fmt.Printf(" mb_per_sec=%.1f failed=%d", float64(bytes.Load())/secs/1e6, failed.Load())
	if *pid > 0 {
		cores := float64(cpu1-cpu0) / clockTicks / secs
		fmt.Printf(" cpu_cores=%.3f peak_rss_mb=%.1f end_rss_mb=%.1f", cores, float64(peak.Load())/(1<<20), float64(endRSS)/(1<<20))
		if mode == "echo" && ops.Load() > 0 {
			fmt.Printf(" cpu_us_per_op=%.3f", float64(cpu1-cpu0)/clockTicks*1e6/float64(ops.Load()))
		}
		if mode == "download" && bytes.Load() > 0 {
			fmt.Printf(" cpu_us_per_mb=%.1f", float64(cpu1-cpu0)/clockTicks*1e6/(float64(bytes.Load())/1e6))
		}
	}
	fmt.Println()
}

// dial connects to the proxy and, with a path, upgrades to WebSocket there.
func dial(addr, path string) (net.Conn, *bufio.Reader, error) {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, nil, err
	}
	br := bufio.NewReaderSize(c, 64<<10)
	if path == "" {
		return c, br, nil
	}
	_, err = io.WriteString(c, "GET "+path+" HTTP/1.1\r\nHost: bench\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n")
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	status, err := br.ReadString('\n')
	if err != nil || !strings.Contains(status, " 101 ") {
		c.Close()
		return nil, nil, errors.Join(err, fmt.Errorf("handshake: %q", status))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			c.Close()
			return nil, nil, err
		}
		if line == "\r\n" {
			return c, br, nil
		}
	}
}

// clockTicks is the kernel's USER_HZ, what /proc/N/stat counts CPU time in.
const clockTicks = 100

// procCPU returns the user and system ticks /proc/pid/stat reports.
func procCPU(pid int) (int64, error) {
	if pid <= 0 {
		return 0, nil
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, err
	}
	s := string(b)
	// The command is in parentheses and may hold spaces; fields count from
	// after it: utime is field 14 and stime 15 of the whole line.
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+2:])
	u, _ := strconv.ParseInt(f[11], 10, 64)
	st, _ := strconv.ParseInt(f[12], 10, 64)
	return u + st, nil
}

// procRSS returns the resident memory /proc/pid/status reports, in bytes.
func procRSS(pid int) (int64, error) {
	if pid <= 0 {
		return 0, errors.New("no pid")
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0, err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb << 10, nil
		}
	}
	return 0, errors.New("no VmRSS")
}
