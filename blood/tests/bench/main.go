// Load generator for a Minecraft proxy: plays two servers, Mojang's session server and many 26.4.1
// clients at once. It prints one line of JSON.
//
//	bench -port PROXY_PORT -pid PROXY_PID -mode status|login|switch|play|flood|idle [-online]
//
// The servers listen on the two ports after the proxy's, the session server on the third.
package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	port    = flag.Int("port", 25565, "")
	pid     = flag.Int("pid", 0, "")
	mode    = flag.String("mode", "play", "")
	online  = flag.Bool("online", false, "log in with encryption")
	players = flag.Int("players", 500, "")
	warm    = flag.Int("warm", 10, "seconds of load before measuring")
	secs    = flag.Int("secs", 10, "seconds to measure")
	entity  = flag.Int("entity", 10, "small packets per player and tick")
	chunk   = flag.Int("chunk", 1, "chunk packets per player and second")
	conc    = flag.Int("conc", 64, "parallel logins, pings or switches")
)

const (
	protocol  = 779
	threshold = 256
	// Packets of the play state. Proxies know the first five and pass the others on unread.
	playJoin, playKeepAlive, playRestart, playDisconnect = 0x33, 0x2e, 0x79, 0x21
	playMove, playChunk                                  = 0x37, 0x2f
	sendCommand, sendRestarted, sendKeepAlive, sendMove  = 0x07, 0x10, 0x1c, 0x1e
)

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
	mu   sync.Mutex
	enc  *cfb8
}

func wrap(c net.Conn) *conn { return &conn{c: c, r: bufio.NewReaderSize(c, 16384)} }

// raw writes whole frames. It encrypts them in place, so a shared frame must be copied first.
func (c *conn) raw(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enc != nil {
		c.enc.apply(b)
	}
	_, err := c.c.Write(b)
	return err
}
func (c *conn) send(p ...byte) error { return c.raw(frame(c.comp, p)) }

// frame makes a packet's bytes.
func frame(comp bool, p []byte) []byte {
	if !comp {
		return append(putVar(make([]byte, 0, len(p)+3), len(p)), p...)
	}
	if len(p) < threshold {
		b := putVar(make([]byte, 0, len(p)+4), len(p)+1)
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

// next reads a packet. It answers only the id 0xff for a compressed one, which is never of interest.
func (c *conn) next() ([]byte, error) {
	n, err := getVar(c.r)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > 1<<21 {
		return nil, fmt.Errorf("bad length %d", n)
	}
	if cap(c.buf) < n {
		c.buf = make([]byte, n)
	}
	b := c.buf[:n]
	if _, err = io.ReadFull(c.r, b); err != nil {
		return nil, err
	}
	if !c.comp {
		return b, nil
	}
	if b[0] == 0 {
		return b[1:], nil
	}
	return []byte{0xff}, nil
}

var (
	counting       atomic.Bool
	done           atomic.Int64
	bad            atomic.Int64
	up, down, size atomic.Int64
	latMu          sync.Mutex
	lat            []int64
	start          = time.Now()
	ending         atomic.Bool
	chunkFrame     []byte
	registry       []byte
	joinPacket     []byte
	firstError     sync.Once
)

func now() int64 { return int64(time.Since(start)) }

func failed(err error) {
	if ending.Load() {
		return
	}
	bad.Add(1)
	firstError.Do(func() { fmt.Fprintln(os.Stderr, "first failure:", err) })
}

func note(ns int64) {
	latMu.Lock()
	lat = append(lat, ns)
	latMu.Unlock()
}

// Servers

func serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go backend(wrap(c))
	}
}

// until skips packets up to the one with this id.
func (c *conn) until(id byte) error {
	for {
		p, err := c.next()
		if err != nil || p[0] == id {
			return err
		}
	}
}

func backend(c *conn) {
	defer c.c.Close()
	if _, err := c.next(); err != nil { // the handshake
		return
	}
	s, err := c.next()
	if err != nil {
		return
	}
	n := int(s[1])
	name, id := string(s[2:2+n]), append([]byte{}, s[2+n:2+n+16]...)
	c.send(putVar([]byte{3}, threshold)...)
	ok := putStr(append([]byte{2}, id...), name)
	ok = append(append(ok, 0), id...) // no properties, and a session id
	c.send(append(ok, 2)...)          // compress from the configuration on
	if c.until(3) != nil {
		return
	}
	c.comp = true
	c.raw(append([]byte{}, registry...))
	c.send(3)
	if c.until(3) != nil {
		return
	}
	c.send(joinPacket...)
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			p, err := c.next()
			if err != nil {
				return
			}
			if p[0] == sendMove && counting.Load() {
				if up.Add(1)%16 == 0 {
					note(now() - int64(binary.BigEndian.Uint64(p[1:])))
				}
			}
		}
	}()
	switch *mode {
	case "flood":
		b := bytes.Repeat(chunkFrame, 4)
		for c.raw(b) == nil {
		}
	case "play":
		c.world(gone)
	case "idle":
		// The answers keep the players from being dropped.
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for c.send(playKeepAlive, 0, 0, 0, 0, 0, 0, 0, 1) == nil {
			select {
			case <-gone:
				return
			case <-t.C:
			}
		}
	default:
		<-gone
	}
}

// world sends what a busy server sends: small packets every tick, and now and then a chunk.
func (c *conn) world(gone chan struct{}) {
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	var b []byte
	p := make([]byte, 17)
	p[0], p[1] = playMove, 5
	for n := rand.Intn(200); ; n++ {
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
			b = append(b, 10, 0, playKeepAlive, 0, 0, 0, 0, 0, 0, 0, 1)
		}
		if c.raw(b) != nil {
			return
		}
		select {
		case <-gone:
			return
		case <-t.C:
		}
	}
}

// sessions vouches for everybody, as Mojang's session server does for real accounts.
func sessions(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("username")
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"id":"%x","name":"%s","properties":[{"name":"textures","value":"%s","signature":"%s"}]}`,
		md5.Sum([]byte(name)), name, strings.Repeat("dGV4", 90), strings.Repeat("c2ln", 228))
}

// Clients

func dial(next byte) (*conn, error) {
	nc, err := net.DialTimeout("tcp", addr(0), 10*time.Second)
	if err != nil {
		return nil, err
	}
	nc.(*net.TCPConn).SetLinger(0)
	nc.SetDeadline(time.Now().Add(20 * time.Second))
	c := wrap(nc)
	h := putStr(putVar([]byte{0}, protocol), "localhost")
	return c, c.send(append(h, byte(*port>>8), byte(*port), next)...)
}

func addr(offset int) string { return "127.0.0.1:" + strconv.Itoa(*port+offset) }

// join logs in and returns once the server's join packet is there.
func join(name string) (*conn, error) {
	c, err := dial(2)
	if err == nil {
		if err = c.login(name); err == nil {
			err = c.configure()
		}
		if err != nil {
			c.c.Close()
		}
	}
	return c, err
}

func (c *conn) login(name string) error {
	id := md5.Sum([]byte(name))
	c.send(append(putStr([]byte{0}, name), id[:]...)...)
	var keys *session
	for {
		p, err := c.next()
		if err != nil {
			return err
		}
		switch p[0] {
		case 1:
			if keys, err = exchange(p[1:], name); err != nil {
				return err
			}
			c.send(append(append(putVar([]byte{1}, len(keys.public)), keys.public...), keys.digest...)...)
		case 6:
			c.send(5)
			c.mu.Lock()
			c.enc = keys.up
			c.mu.Unlock()
			c.r = bufio.NewReaderSize(decrypted{c.c, keys.down}, 16384)
		case 3: // the threshold, which the success switches on
		case 2:
			if *online != (keys != nil) {
				return fmt.Errorf("encrypted: %v", keys != nil)
			}
			c.send(3)
			c.comp = p[len(p)-1]&2 != 0
			if !c.comp {
				return fmt.Errorf("the proxy does not compress")
			}
			c.send(append(putStr([]byte{0}, "en_us"), 10, 0, 1, 127, 1, 0, 1, 0)...)
			c.send(putStr(putStr([]byte{2}, "minecraft:brand"), "vanilla")...)
			return nil
		case 0:
			return fmt.Errorf("refused: %s", p[1:])
		}
	}
}

// configure goes through the configuration into the world.
func (c *conn) configure() error {
	for {
		p, err := c.next()
		if err != nil {
			return err
		}
		switch p[0] {
		case 2:
			return fmt.Errorf("kicked while configuring: %q", p[1:])
		case 4:
			c.send(p...)
		case 15:
			c.send(7, 0)
		case 3:
			c.send(3)
			for {
				if p, err = c.next(); err != nil {
					return err
				}
				if p[0] == playJoin {
					c.c.SetDeadline(time.Time{})
					return nil
				}
				if p[0] == playDisconnect {
					return fmt.Errorf("kicked: %q", p[1:])
				}
			}
		}
	}
}

// walk moves the player every tick.
func (c *conn) walk() {
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	p := make([]byte, 26)
	p[0] = sendMove
	for range t.C {
		binary.BigEndian.PutUint64(p[1:], uint64(now()))
		if c.send(p...) != nil {
			return
		}
	}
}

// listen reads what the server sends, and answers keep-alives.
func (c *conn) listen() error {
	n := 0
	for {
		p, err := c.next()
		if err != nil {
			return err
		}
		switch p[0] {
		case playMove:
			if counting.Load() {
				down.Add(1)
				if n++; n%64 == 0 {
					note(now() - int64(binary.BigEndian.Uint64(p[2:])))
				}
			}
		case playKeepAlive:
			c.send(append([]byte{sendKeepAlive}, p[1:]...)...)
		case playRestart:
			c.send(sendRestarted)
			return nil
		}
	}
}

func (c *conn) drain() {
	b := make([]byte, 262144)
	for {
		n, err := c.c.Read(b)
		if err != nil {
			failed(err)
			return
		}
		if counting.Load() {
			size.Add(int64(n))
		}
	}
}

// usage is the CPU time and the resident memory of a process.
func usage(pid int) (time.Duration, float64) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0
	}
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+2:]))
	u, _ := strconv.Atoi(f[11])
	s, _ := strconv.Atoi(f[12])
	rss, _ := strconv.ParseFloat(f[21], 64)
	return time.Duration(u+s) * 10 * time.Millisecond, rss * float64(os.Getpagesize()) / 1e6
}

func own() time.Duration {
	var r syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}

// repeat runs f in conc places at once until the end.
func repeat(f func(worker, round int) error) {
	for w := range *conc {
		go func() {
			for i := 0; !ending.Load(); i++ {
				t := time.Now()
				if err := f(w, i); err != nil {
					failed(err)
					time.Sleep(10 * time.Millisecond)
				} else if counting.Load() {
					done.Add(1)
					note(int64(time.Since(t)))
				}
			}
		}()
	}
}

func crowd(n int) []*conn {
	cs := make([]*conn, n)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 32)
	for i := range cs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			c, err := join("player" + strconv.Itoa(i))
			if err != nil {
				failed(err)
				return
			}
			cs[i] = c
			if *mode == "play" || *mode == "idle" {
				go func() { failed(c.listen()) }()
			}
		})
	}
	wg.Wait()
	return cs
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	flag.Parse()
	data := make([]byte, 24576)
	r := rand.New(rand.NewSource(1))
	for i := range data { // block data: few distinct values in runs
		if data[i] = byte(r.Intn(40)); i%8 != 0 {
			data[i] = data[i-1]
		}
	}
	chunkFrame = frame(true, append([]byte{playChunk}, data...))
	for i := 0; i < 20; i++ {
		registry = append(registry, frame(true, append(putStr([]byte{7}, "minecraft:registry"+strconv.Itoa(i)), data[i*1000:i*1000+1000]...))...)
	}
	world := "minecraft:overworld"
	j := putStr([]byte{playJoin, 0, 0, 0, 1, 0, 1}, world)
	j = putStr(append(j, 100, 10, 10, 0, 1, 0, 0), world)
	joinPacket = append(j, 0, 0, 0, 0, 0, 63, 1, 0)

	for i := 1; i <= 2; i++ {
		l, err := net.Listen("tcp", addr(i))
		check(err)
		go serve(l)
	}
	l, err := net.Listen("tcp", addr(3))
	check(err)
	go http.Serve(l, http.HandlerFunc(sessions))

	_, rss0 := usage(*pid)
	switch *mode {
	case "status":
		repeat(func(int, int) error {
			c, err := dial(1)
			if err != nil {
				return err
			}
			defer c.c.Close()
			c.send(0)
			if _, err = c.next(); err != nil {
				return err
			}
			c.send(1, 0, 0, 0, 0, 0, 0, 0, 1)
			_, err = c.next()
			return err
		})
	case "login":
		repeat(func(w, i int) error {
			c, err := join(fmt.Sprintf("p%d_%d", w, i))
			if err == nil {
				c.c.Close()
			}
			return err
		})
	case "switch":
		*conc = min(*conc, *players)
		cs := crowd(*players)
		turn := make(chan int, len(cs))
		for i := range cs {
			turn <- i
		}
		at := make([]int, len(cs))
		repeat(func(int, int) error {
			i := <-turn
			defer func() { turn <- i }()
			c := cs[i]
			if c == nil {
				return fmt.Errorf("never joined")
			}
			at[i]++
			c.c.SetDeadline(time.Now().Add(20 * time.Second))
			c.send(putStr([]byte{sendCommand}, "server "+string("ab"[at[i]%2]))...)
			if err := c.listen(); err != nil {
				return err
			}
			return c.configure()
		})
	case "play":
		for _, c := range crowd(*players) {
			if c != nil {
				go c.walk()
			}
		}
	case "flood":
		for _, c := range crowd(*players) {
			if c != nil {
				go c.walk() // proxies drop a player who says nothing for long
				go c.drain()
			}
		}
	case "idle":
		crowd(*players)
	}

	time.Sleep(time.Duration(*warm) * time.Second)
	cpu0, _ := usage(*pid)
	own0, t0 := own(), time.Now()
	counting.Store(true)
	time.Sleep(time.Duration(*secs) * time.Second)
	counting.Store(false)
	el := time.Since(t0).Seconds()
	cpu1, rss := usage(*pid)
	load := (own() - own0).Seconds() / el
	ending.Store(true)
	cpu := (cpu1 - cpu0).Seconds()
	out := map[string]any{"mode": *mode, "online": *online, "players": *players, "failed": bad.Load(),
		"cores": cpu / el, "load_cores": load, "rss": rss, "rss_start": rss0}
	switch *mode {
	case "play":
		out["down"], out["up"] = float64(down.Load())/el, float64(up.Load())/el
	case "flood":
		out["mb_s"] = float64(size.Load()) / el / 1e6
		out["cpu_s_gb"] = cpu / (float64(max(size.Load(), 1)) / 1e9)
	case "idle":
	default:
		out["rate"], out["cpu_ms"] = float64(done.Load())/el, cpu*1000/float64(max(done.Load(), 1))
	}
	latMu.Lock()
	sort.Slice(lat, func(a, b int) bool { return lat[a] < lat[b] })
	if n := len(lat); n > 0 {
		for name, q := range map[string]float64{"p50": .5, "p99": .99, "p999": .999, "max": 1} {
			out[name] = float64(lat[int(float64(n-1)*q)]) / 1e6
		}
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	os.Exit(0)
}
