package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
)

// cfb8 is AES in the mode Minecraft uses, which encrypts a block for every byte.
type cfb8 struct {
	block   cipher.Block
	encrypt bool
	iv, out [16]byte
}

func (c *cfb8) apply(b []byte) {
	for i, x := range b {
		c.block.Encrypt(c.out[:], c.iv[:])
		y := x ^ c.out[0]
		b[i] = y
		if !c.encrypt {
			y = x
		}
		lo, hi := binary.LittleEndian.Uint64(c.iv[:]), binary.LittleEndian.Uint64(c.iv[8:])
		binary.LittleEndian.PutUint64(c.iv[:], lo>>8|hi<<56)
		binary.LittleEndian.PutUint64(c.iv[8:], hi>>8|uint64(y)<<56)
	}
}

type decrypted struct {
	net.Conn
	c *cfb8
}

func (d decrypted) Read(b []byte) (int, error) {
	n, err := d.Conn.Read(b)
	d.c.apply(b[:n])
	return n, err
}

// session is what a 26.4 client derives from the proxy's encryption request.
type session struct {
	public, digest []byte
	up, down       *cfb8
}

var curve = ecdh.X25519()
var x509Prefix = []byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00}

// exchange answers a request: a salt, the proxy's name, its X25519 key, and whether to authenticate.
func exchange(p []byte, name string) (*session, error) {
	salt := p[:8]
	r := bytes.NewReader(p[8:])
	n, _ := getVar(r)
	server := make([]byte, n)
	r.Read(server)
	n, _ = getVar(r)
	theirs := make([]byte, n)
	r.Read(theirs)
	auth, err := r.ReadByte()
	if err != nil || n != 44 {
		return nil, fmt.Errorf("bad encryption request")
	}
	private, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	peer, err := curve.NewPublicKey(theirs[12:])
	if err != nil {
		return nil, err
	}
	secret, err := private.ECDH(peer)
	if err != nil {
		return nil, err
	}
	salts := append([]byte{}, salt...)
	for _, s := range []uint64{3195254534265565831, 8302438179253405948, 6794457759077931664} {
		salts = binary.BigEndian.AppendUint64(salts, s)
	}
	prk, _ := hkdf.Extract(sha256.New, secret, salts)
	who := fmt.Sprintf("a=%s;b=%s", server, name)
	expand := func(what string, n int) []byte { k, _ := hkdf.Expand(sha256.New, prk, what, n); return k }
	downKey := expand(fmt.Sprintf("a_to_b;%s;protocol=%d", who, protocol), 16)
	upKey := expand(fmt.Sprintf("b_to_a;%s;protocol=%d", who, protocol), 16)

	s := &session{public: append(append([]byte{}, x509Prefix...), private.PublicKey().Bytes()...)}
	kind := byte(2)
	if auth != 0 {
		kind = 1
	}
	m := hmac.New(sha256.New, expand("verify;"+who, 32))
	m.Write(bytes.Join([][]byte{binary.BigEndian.AppendUint32(nil, protocol), salt, {kind}, server, theirs, []byte(name), s.public}, []byte("+")))
	s.digest = m.Sum(nil)

	// The IVs come from java.util.Random, seeded with the digest's Arrays.hashCode.
	h := int32(1)
	for _, b := range s.digest {
		h = 31*h + int32(int8(b))
	}
	seed := (uint64(int64(h)) ^ 0x5DEECE66D) & (1<<48 - 1)
	ivs := make([]byte, 0, 32)
	for range 8 {
		seed = (seed*0x5DEECE66D + 11) & (1<<48 - 1)
		ivs = binary.LittleEndian.AppendUint32(ivs, uint32(seed>>16))
	}
	make8 := func(key, iv []byte, encrypt bool) *cfb8 {
		b, _ := aes.NewCipher(key)
		return &cfb8{block: b, encrypt: encrypt, iv: [16]byte(iv)}
	}
	s.down, s.up = make8(downKey, ivs[:16], false), make8(upKey, ivs[16:], true)
	return s, nil
}
