// Load generator for a Minecraft proxy: plays the server and many 1.8 clients at once.
//
//	bench -proxy ADDR -listen ADDR -pid PROXY_PID -mode status|login|play|flood
package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	proxy   = flag.String("proxy", "127.0.0.1:25565", "")
	listen  = flag.String("listen", "127.0.0.1:25566", "")
	pid     = flag.Int("pid", 0, "")
	mode    = flag.String("mode", "play", "")
	players = flag.Int("players", 500, "")
	secs    = flag.Int("secs", 10, "")
	entity  = flag.Int("entity", 10, "small packets per player and tick")
	chunk   = flag.Int("chunk", 1, "chunk packets per player and second")
	conc    = flag.Int("conc", 64, "parallel logins or pings")
)

const threshold = 256

func putVar(b []byte, v int) []byte {
	u := uint32(v)
	for u >= 0x80 {
		b = append(b, byte(u)|0x80)
		u >>= 7
	}
	return append(b, byte(u))
}
func putStr(b []byte, s string) []byte { return append(putVar(b, len(s)), s...) }
func getVar(r io.ByteReader) (int, error) {
	var v uint32
	for i := 0; i < 5; i++ {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(c&0x7f) << (7 * i)
		if c&0x80 == 0 {
			return int(int32(v)), nil
		}
	}
	return 0, fmt.Errorf("long varint")
}

type conn struct {
	c    net.Conn
	r    *bufio.Reader
	comp bool
	buf  []byte
	z    io.ReadCloser
}

func wrap(c net.Conn) *conn { return &conn{c: c, r: bufio.NewReaderSize(c, 16384)} }

// frame makes a packet's bytes. Compressed ones can be made once and sent often.
func frame(comp bool, p []byte) []byte {
	if !comp {
		return append(putVar(nil, len(p)), p...)
	}
	if len(p) < threshold {
		b := putVar(nil, len(p)+1)
		return append(append(b, 0), p...)
	}
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(p)
	w.Close()
	head := putVar(nil, len(p))
	b := putVar(nil, len(head)+z.Len())
	return append(append(b, head...), z.Bytes()...)
}

// next reads a packet. Large ones are inflated only when full is set.
func (c *conn) next(full bool) ([]byte, int, error) {
	n, err := getVar(c.r)
	if err != nil {
		return nil, 0, err
	}
	if n < 0 || n > 1<<21 {
		return nil, 0, fmt.Errorf("bad length %d", n)
	}
	if cap(c.buf) < n {
		c.buf = make([]byte, n)
	}
	b := c.buf[:n]
	if _, err = io.ReadFull(c.r, b); err != nil {
		return nil, 0, err
	}
	if c.comp {
		r := bytes.NewReader(b)
		size, err := getVar(r)
		if err != nil {
			return nil, 0, err
		}
		rest := b[n-r.Len():]
		if size == 0 {
			return rest, n, nil
		}
		if !full {
			return nil, n, nil
		}
		z, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			return nil, 0, err
		}
		out := make([]byte, size)
		_, err = io.ReadFull(z, out)
		return out, n, err
	}
	return b, n, nil
}

var (
	counting            atomic.Bool
	down, up, downBytes atomic.Int64
	lost                atomic.Int64
	latMu               sync.Mutex
	lat                 []int64
	start               = time.Now()
	stop                = make(chan struct{})
	chunkFrame          []byte
	joined              atomic.Int64
)

func now() int64 { return int64(time.Since(start)) }

func serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go backend(wrap(c))
	}
}

func backend(c *conn) {
	defer c.c.Close()
	h, _, err := c.next(true)
	if err != nil {
		return
	}
	if h[len(h)-1] == 1 {
		c.next(true)
		c.c.Write(frame(false, putStr([]byte{0}, `{"version":{"name":"x","protocol":47},"players":{"max":1,"online":0},"description":{"text":"x"}}`)))
		return
	}
	s, _, err := c.next(true)
	if err != nil {
		return
	}
	name := string(s[2:])
	c.c.Write(frame(false, putVar([]byte{3}, threshold)))
	c.comp = true
	ok := putStr(putStr([]byte{2}, "00000000-0000-0000-0000-000000000001"), name)
	c.c.Write(frame(true, ok))
	join := append([]byte{1, 0, 0, 0, 1, 0, 0, 0, 100}, putStr(nil, "default")...)
	c.c.Write(frame(true, append(join, 0)))
	go func() {
		for {
			p, _, err := c.next(false)
			if err != nil {
				return
			}
			if len(p) > 9 && p[0] == 4 && counting.Load() {
				up.Add(1)
				note(now() - int64(binary.BigEndian.Uint64(p[1:])))
			}
		}
	}()
	if *mode == "flood" {
		var b []byte
		for i := 0; i < 4; i++ {
			b = append(b, chunkFrame...)
		}
		for {
			if _, err := c.c.Write(b); err != nil {
				return
			}
		}
	}
	if *mode != "play" {
		<-stop
		return
	}
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	var b []byte
	p := make([]byte, 17)
	p[0], p[1] = 0x18, 5
	for n := 0; ; n++ {
		b = b[:0]
		binary.BigEndian.PutUint64(p[2:], uint64(now()))
		for i := 0; i < *entity; i++ {
			b = append(append(b, byte(len(p)+1), 0), p...)
		}
		for i := 0; i < *chunk; i++ {
			if n%20 == i%20 {
				b = append(b, chunkFrame...)
			}
		}
		if n%200 == 0 {
			b = append(b, frame(true, []byte{0, 1})...)
		}
		if _, err := c.c.Write(b); err != nil {
			return
		}
		<-t.C
	}
}

func note(ns int64) {
	if rand.Intn(16) != 0 {
		return
	}
	latMu.Lock()
	lat = append(lat, ns)
	latMu.Unlock()
}

func hello(c net.Conn, next byte) error {
	h := putStr(putVar([]byte{0}, 47), "localhost")
	h = append(h, 0x63, 0xdd, next)
	_, err := c.Write(frame(false, h))
	return err
}

// join logs in and returns once the server's join packet is there.
func join(i int) (*conn, error) {
	nc, err := net.DialTimeout("tcp", *proxy, 10*time.Second)
	if err != nil {
		return nil, err
	}
	c := wrap(nc)
	nc.SetDeadline(time.Now().Add(20 * time.Second))
	if err := hello(nc, 2); err != nil {
		return nil, err
	}
	nc.Write(frame(false, putStr([]byte{0}, "bot"+strconv.Itoa(i))))
	play := false
	for {
		p, _, err := c.next(true)
		if err != nil {
			nc.Close()
			return nil, err
		}
		switch {
		case !play && p[0] == 3:
			c.comp = true
		case !play && p[0] == 2:
			play = true
		case !play && p[0] == 0, play && p[0] == 0x40:
			nc.Close()
			return nil, fmt.Errorf("kicked: %s", p[1:])
		case play && p[0] == 1:
			nc.SetDeadline(time.Time{})
			joined.Add(1)
			return c, nil
		}
	}
}

func client(c *conn) {
	if *mode == "play" {
		go func() {
			time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)
			t := time.NewTicker(50 * time.Millisecond)
			defer t.Stop()
			p := make([]byte, 26)
			p[0] = 4
			for {
				select {
				case <-stop:
					return
				case <-t.C:
				}
				binary.BigEndian.PutUint64(p[1:], uint64(now()))
				if _, err := c.c.Write(frame(true, p)); err != nil {
					return
				}
			}
		}()
	}
	for {
		p, n, err := c.next(false)
		if err != nil {
			select {
			case <-stop:
			default:
				lost.Add(1)
			}
			return
		}
		if counting.Load() {
			down.Add(1)
			downBytes.Add(int64(n))
			if len(p) == 17 && p[0] == 0x18 {
				note(now() - int64(binary.BigEndian.Uint64(p[2:])))
			}
		}
		if len(p) == 2 && p[0] == 0 {
			c.c.Write(frame(true, p))
		}
	}
}

// usage is the proxy's CPU seconds and resident megabytes so far.
func usage() (float64, float64) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", *pid))
	if err != nil {
		return 0, 0
	}
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+2:]))
	u, _ := strconv.ParseFloat(f[11], 64)
	s, _ := strconv.ParseFloat(f[12], 64)
	rss, _ := strconv.ParseFloat(f[21], 64)
	return (u + s) / 100, rss * float64(os.Getpagesize()) / 1e6
}

func die(err error) {
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
}

func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	var at atomic.Int64
	for range *conc {
		wg.Go(func() {
			for i := int(at.Add(1)) - 1; i < n; i = int(at.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

func main() {
	flag.Parse()
	data := make([]byte, 24576)
	r := rand.New(rand.NewSource(1))
	for i := range data { // block data: few distinct values in runs
		if i%8 == 0 {
			data[i] = byte(r.Intn(40))
		} else {
			data[i] = data[i-1]
		}
	}
	cp := []byte{0x21, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1}
	chunkFrame = frame(true, append(putVar(cp, len(data)), data...))

	if *mode == "status" {
		var ok, bad atomic.Int64
		cpu0, _ := usage()
		t0 := time.Now()
		end := t0.Add(time.Duration(*secs) * time.Second)
		parallel(*conc, func(int) {
			for time.Now().Before(end) {
				t := time.Now()
				c, err := net.DialTimeout("tcp", *proxy, 5*time.Second)
				if err != nil {
					bad.Add(1)
					continue
				}
				c.SetDeadline(time.Now().Add(5 * time.Second))
				hello(c, 1)
				c.Write([]byte{1, 0})
				if _, _, err = wrap(c).next(true); err != nil {
					bad.Add(1)
				} else {
					ok.Add(1)
					latMu.Lock()
					lat = append(lat, int64(time.Since(t)))
					latMu.Unlock()
				}
				c.(*net.TCPConn).SetLinger(0)
				c.Close()
			}
		})
		cpu1, rss := usage()
		report("status/s", float64(ok.Load())/time.Since(t0).Seconds(), bad.Load(), cpu1-cpu0, time.Since(t0).Seconds(), rss)
		return
	}

	l, err := net.Listen("tcp", *listen)
	die(err)
	go serve(l)
	cs := make([]*conn, *players)
	cpu0, rss0 := usage()
	t0 := time.Now()
	var bad atomic.Int64
	var first sync.Once
	parallel(*players, func(i int) {
		t := time.Now()
		c, err := join(i)
		if err != nil {
			bad.Add(1)
			first.Do(func() { fmt.Println("join failed:", err) })
			return
		}
		cs[i] = c
		if *mode == "login" {
			latMu.Lock()
			lat = append(lat, int64(time.Since(t)))
			latMu.Unlock()
		}
		go client(c)
	})
	took := time.Since(t0).Seconds()
	cpu1, _ := usage()
	if *mode == "login" {
		time.Sleep(2 * time.Second)
		_, rss := usage()
		report("logins/s", float64(joined.Load())/took, bad.Load(), cpu1-cpu0, took, rss)
		fmt.Printf("  KB per idle player %.1f\n", (rss-rss0)*1000/float64(joined.Load()))
		os.Exit(0)
	}
	time.Sleep(2 * time.Second)
	counting.Store(true)
	cpu0, _ = usage()
	t0 = time.Now()
	time.Sleep(time.Duration(*secs) * time.Second)
	counting.Store(false)
	el := time.Since(t0).Seconds()
	cpu1, rss := usage()
	close(stop)
	fmt.Printf("  players %d, up %.0f packets/s, down %.1f MB/s\n", joined.Load(), float64(up.Load())/el, float64(downBytes.Load())/el/1e6)
	report("down packets/s", float64(down.Load())/el, bad.Load()+lost.Load(), cpu1-cpu0, el, rss)
	os.Exit(0)
}

func report(what string, rate float64, failed int64, cpu, el, rss float64) {
	fmt.Printf("  %s %.0f, failed %d, proxy CPU %.2f cores, RSS %.0f MB\n", what, rate, failed, cpu/el, rss)
	latMu.Lock()
	sort.Slice(lat, func(a, b int) bool { return lat[a] < lat[b] })
	if n := len(lat); n > 0 {
		q := func(p float64) float64 { return float64(lat[int(float64(n-1)*p)]) / 1e6 }
		fmt.Printf("  latency ms p50 %.2f p99 %.2f p99.9 %.2f max %.2f\n", q(.5), q(.99), q(.999), q(1))
	}
	latMu.Unlock()
}
