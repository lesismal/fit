// Adapted from HttpArena (scripts/resilience/attacker), MIT License.
// Copyright (c) 2026 Diogo Martins; see LICENSE in this directory.

// abort-storm and fd-exhaustion: the two attacks that run the entry with its
// descriptor limit cut to RES_NOFILE (fitbench resilience starts the container
// at that limit). At that limit a server that leaks one descriptor per
// connection, or mishandles running out of them, shows it inside one attack:
// it stops accepting, which the liveness and recovery probes read.
package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// abortStage takes one fresh connection to a point in an exchange; the worker
// then drops it, with a reset unless fin is set. run reports whether the
// server closed the connection first.
type abortStage struct {
	port int  // 0: the attack's own port
	tls  bool // complete a TLS handshake before run
	fin  bool // close with a FIN instead of a reset
	run  func(conn net.Conn) (reaped bool)
}

// rst drops a TCP connection with a reset: SO_LINGER 0, then close.
func rst(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetLinger(0)
	}
	conn.Close()
}

// send writes b; true if the server had already closed the connection.
func send(conn net.Conn, b []byte) bool {
	conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err := conn.Write(b)
	return err != nil && !isTimeout(err)
}

// halfClose sends a FIN and keeps the connection open for reading.
func halfClose(conn net.Conn) bool {
	if tc, ok := conn.(*net.TCPConn); ok {
		return tc.CloseWrite() != nil
	}
	return false
}

// awaitBytes waits up to d for the first bytes of a response, so the server
// is mid-write when the connection drops; true if it closed first instead.
func awaitBytes(conn net.Conn, d time.Duration) bool {
	buf := make([]byte, 4096)
	conn.SetReadDeadline(time.Now().Add(d))
	_, err := conn.Read(buf)
	return err != nil && !isTimeout(err)
}

// truncatedClientHello is the start of a TLS 1.2+ ClientHello whose record
// announces 512 bytes: the server's TLS stack is left waiting for the rest.
var truncatedClientHello = append([]byte{
	0x16, 0x03, 0x01, 0x02, 0x00, // handshake record, 512 bytes
	0x01, 0x00, 0x01, 0xfc, // ClientHello, 508 bytes
	0x03, 0x03, // client_version TLS 1.2
}, make([]byte, 32)...) // random

func abortStages(c *config) []abortStage {
	get := func(path string) []byte {
		return []byte(fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\n\r\n", path, c.host))
	}
	partHeaders := []byte(fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nX-Pad: aaaa", c.path, c.host))
	bodyHead := []byte(fmt.Sprintf("POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/octet-stream\r\n"+
		"Content-Length: %d\r\n\r\n", c.bodyPath, c.host, 1<<20))
	body := make([]byte, 64<<10)
	pipelined := []byte(strings.Repeat(string(get(c.path)), 256))
	large := get(c.largePath)

	stages := []abortStage{
		// Before a byte, then partway through the request line, the headers, the body.
		{run: func(conn net.Conn) bool { return false }},
		{run: func(conn net.Conn) bool { return send(conn, []byte("GET "+c.path)) }},
		{run: func(conn net.Conn) bool { return send(conn, partHeaders) }},
		{run: func(conn net.Conn) bool { return send(conn, bodyHead) || send(conn, body) }},
		// While the server writes: a 300 KB file, then 256 pipelined responses.
		// Its next write meets a reset socket (EPIPE; SIGPIPE if not ignored).
		{run: func(conn net.Conn) bool { return send(conn, large) || awaitBytes(conn, time.Second) }},
		{run: func(conn net.Conn) bool { return send(conn, pipelined) || awaitBytes(conn, time.Second) }},
		// A FIN partway through the headers: the server reads end-of-stream and
		// has to close its side too, or the descriptor stays behind in CLOSE_WAIT.
		{fin: true, run: func(conn net.Conn) bool { return send(conn, partHeaders) }},
		// A FIN after the request, then the reset once the answer is flowing. The
		// FIN puts the server's socket in CLOSE_WAIT, where the kernel reports the
		// reset as EPIPE rather than ECONNRESET: its next write raises SIGPIPE,
		// which ends a process that neither ignores it nor writes with
		// MSG_NOSIGNAL.
		{run: func(conn net.Conn) bool { return send(conn, large) || halfClose(conn) || awaitBytes(conn, time.Second) }},
		{run: func(conn net.Conn) bool {
			return send(conn, pipelined) || halfClose(conn) || awaitBytes(conn, time.Second)
		}},
	}
	if c.tlsPort > 0 {
		stages = append(stages,
			// Partway through a handshake, and mid-response under the TLS records.
			abortStage{port: c.tlsPort, run: func(conn net.Conn) bool { return send(conn, truncatedClientHello) }},
			abortStage{port: c.tlsPort, tls: true, run: func(conn net.Conn) bool {
				return send(conn, large) || awaitBytes(conn, time.Second)
			}},
		)
	}
	if c.h2cPort > 0 {
		// Sixty-four streams open on one h2c connection when it drops.
		opener := append(append([]byte{}, h2Preface...), frame(0x4, 0, 0, nil)...)
		block := h2GetBlockPath(c.host, c.path)
		for sid := uint32(1); sid < 128; sid += 2 {
			opener = append(opener, frame(0x1, 0x5, sid, block)...)
		}
		stages = append(stages, abortStage{port: c.h2cPort, run: func(conn net.Conn) bool {
			return send(conn, opener) || awaitBytes(conn, time.Second)
		}})
	}
	return stages
}

// abortStorm runs c.conns workers until the deadline. Each opens a connection,
// takes it to the next stage of abortStages, and drops it: established counts
// the connections dropped, reaped those the server closed first, frames_sent
// the cycles.
func abortStorm(c *config, st *stats) {
	stages := abortStages(c)
	tlsCfg := &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}}
	deadline := time.Now().Add(c.duration)
	var wg sync.WaitGroup
	for w := 0; w < c.conns; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			ct := counter{st: st}
			defer ct.done()
			for k := w; time.Now().Before(deadline); k++ {
				s := stages[k%len(stages)]
				port := c.port
				if s.port != 0 {
					port = s.port
				}
				raw, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", c.host, port), 2*time.Second)
				if err != nil {
					// A server out of descriptors stops accepting: back off a little
					// rather than spin on refusals.
					atomic.AddInt64(&st.ConnectErrors, 1)
					sleepUntil(deadline, 10*time.Millisecond)
					continue
				}
				conn := net.Conn(raw)
				if s.tls {
					tc := tls.Client(raw, tlsCfg)
					tc.SetDeadline(time.Now().Add(2 * time.Second))
					if err := tc.Handshake(); err != nil {
						rst(raw)
						atomic.AddInt64(&st.ConnectErrors, 1)
						continue
					}
					conn = tc
				}
				atomic.AddInt64(&st.Established, 1)
				if s.run(conn) {
					atomic.AddInt64(&st.Reaped, 1)
				}
				if s.fin {
					raw.Close()
				} else {
					rst(raw)
				}
				ct.tally(1, 0)
			}
		}(w)
	}
	wg.Wait()
}

// fdExhaustion opens c.conns keep-alive connections, more than the server's
// descriptor limit, sends one request on each and holds them idle until the
// deadline, then closes them all. established counts the connections the
// server answered, unanswered those it accepted at the kernel level but never
// served (its descriptors had run out), reaped answered ones it closed later.
func fdExhaustion(c *config, st *stats) {
	req := []byte(fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\n\r\n", c.path, c.host))
	deadline := time.Now().Add(c.duration)
	var wg sync.WaitGroup
	for i := 0; i < c.conns; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := net.DialTimeout("tcp", c.addr(), 5*time.Second)
			if err != nil {
				atomic.AddInt64(&st.ConnectErrors, 1)
				return
			}
			defer conn.Close()
			if send(conn, req) {
				atomic.AddInt64(&st.ConnectErrors, 1)
				return
			}
			buf := make([]byte, 4096)
			answered := false
			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			if n, err := conn.Read(buf); n > 0 {
				answered = true
				atomic.AddInt64(&st.Established, 1)
			} else if err != nil && !isTimeout(err) {
				return // closed unanswered: the server shed it
			} else {
				atomic.AddInt64(&st.Unanswered, 1)
			}
			for time.Now().Before(deadline) {
				conn.SetReadDeadline(time.Now().Add(time.Second))
				n, err := conn.Read(buf)
				if n > 0 && !answered && time.Now().Before(deadline) {
					answered = true
					atomic.AddInt64(&st.Unanswered, -1)
					atomic.AddInt64(&st.Established, 1)
				}
				if err != nil && !isTimeout(err) {
					if answered {
						atomic.AddInt64(&st.Reaped, 1)
					}
					return
				}
			}
		}()
	}
	wg.Wait()
}
