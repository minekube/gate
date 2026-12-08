package crypto

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
)

// SessionKeys are the keys negotiated by the 26.4 (protocol 778) login
// key exchange that replaced RSA encryption.
//
// The two AES/CFB8 ciphers use 16 byte keys and 16 byte IVs. IntegrityDigest
// is the HMAC-SHA256 the client is expected to send back in its
// KeyExchange/LoginAcknowledged response.
type SessionKeys struct {
	ServerToClientKey []byte // 16 bytes AES key
	ServerToClientIV  []byte // 16 bytes
	ClientToServerKey []byte // 16 bytes AES key
	ClientToServerIV  []byte // 16 bytes
	IntegrityDigest   []byte // 32 bytes, expected client signature
	ServerID          string // base32hex, 40 chars, for hasJoined
}

// SessionKeyExchange protocol constants.
const (
	sessionSeparator   = '+'
	sessionBase32Hex   = "0123456789ABCDEFGHIJKLMNOPQRSTUV"
	sessionDigestBytes = 32
	// sessionServerIDBytes is how much of the auth MAC is fed to hasJoined.
	sessionServerIDBytes = 25
)

// sessionSalt is the fixed 24 byte HKDF salt (three big-endian int64s) that
// vanilla appends to the per-login salt for every derivation.
var sessionSalt = func() []byte {
	b := make([]byte, 0, 24)
	for _, v := range [...]int64{3195254534265565831, 8302438179253405948, 6794457759077931664} {
		b = binary.BigEndian.AppendUint64(b, uint64(v))
	}
	return b
}()

// GenerateSessionKeyPair returns a fresh X25519 key pair for the login exchange.
func GenerateSessionKeyPair(r io.Reader) (*ecdh.PrivateKey, error) {
	return ecdh.X25519().GenerateKey(r)
}

// ParseSessionPublicKey parses an X.509 SubjectPublicKeyInfo encoded
// X25519 public key, as sent on the wire by 26.4 clients.
func ParseSessionPublicKey(encoded []byte) (*ecdh.PublicKey, error) {
	pk, err := x509.ParsePKIXPublicKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("parse session public key: %w", err)
	}
	k, ok := pk.(*ecdh.PublicKey)
	if !ok || k.Curve() != ecdh.X25519() {
		return nil, fmt.Errorf("expected x25519 public key, but got %T", pk)
	}
	return k, nil
}

// EncodeSessionPublicKey returns the X.509 SubjectPublicKeyInfo encoding of
// an X25519 public key (44 bytes).
func EncodeSessionPublicKey(k *ecdh.PublicKey) ([]byte, error) {
	if k == nil {
		return nil, fmt.Errorf("nil session public key")
	}
	if k.Curve() != ecdh.X25519() {
		return nil, fmt.Errorf("expected x25519 public key")
	}
	return x509.MarshalPKIXPublicKey(k)
}

// DeriveSessionKeysServerSide mirrors Velocity's
// SessionKeyExchange.deriveServerSide and vanilla's server-side derivation.
//
// The HKDF salt is the concatenation of the big-endian salt and the fixed
// sessionSalt constant; the info strings carry the endpoint names, protocol
// version and direction. The IVs are not derived from HKDF at all: vanilla
// seeds java.util.Random with Arrays.hashCode(integrityDigest), so the
// random number generator is reproduced here bit for bit.
func DeriveSessionKeysServerSide(serverKey *ecdh.PrivateKey, serverName string, clientKey *ecdh.PublicKey, clientName string, protocolVersion int, salt int64, authenticate bool) (*SessionKeys, error) {
	if serverKey == nil {
		return nil, fmt.Errorf("nil server session key")
	}
	if clientKey == nil {
		return nil, fmt.Errorf("nil client session key")
	}

	sharedSecret, err := serverKey.ECDH(clientKey)
	if err != nil {
		return nil, fmt.Errorf("derive shared secret: %w", err)
	}

	saltBytes := make([]byte, 0, 8+len(sessionSalt))
	saltBytes = binary.BigEndian.AppendUint64(saltBytes, uint64(salt))
	saltBytes = append(saltBytes, sessionSalt...)

	connectionParams := "a=" + serverName + ";b=" + clientName + ";protocol=" + fmt.Sprint(protocolVersion)
	authParams := "a=" + serverName + ";b=" + clientName

	derive := func(info string, keyLen int) ([]byte, error) {
		key, err := hkdf.Key(sha256.New, sharedSecret, saltBytes, info, keyLen)
		if err != nil {
			return nil, fmt.Errorf("hkdf derive %q: %w", info, err)
		}
		return key, nil
	}

	serverToClientKey, err := derive("a_to_b;"+connectionParams, 16)
	if err != nil {
		return nil, err
	}
	clientToServerKey, err := derive("b_to_a;"+connectionParams, 16)
	if err != nil {
		return nil, err
	}
	authKey, err := derive("authenticate;"+authParams, 32)
	if err != nil {
		return nil, err
	}
	integrityKey, err := derive("verify;"+authParams, 32)
	if err != nil {
		return nil, err
	}

	serverPublic, err := EncodeSessionPublicKey(serverKey.PublicKey())
	if err != nil {
		return nil, err
	}
	clientPublic, err := EncodeSessionPublicKey(clientKey)
	if err != nil {
		return nil, err
	}

	// The integrity signature binds the full exchange transcript.
	var transcript []byte
	transcript = binary.BigEndian.AppendUint32(transcript, uint32(protocolVersion))
	transcript = append(transcript, sessionSeparator)
	transcript = binary.BigEndian.AppendUint64(transcript, uint64(salt))
	transcript = append(transcript, sessionSeparator)
	if authenticate {
		transcript = append(transcript, 1)
	} else {
		transcript = append(transcript, 2)
	}
	transcript = append(transcript, sessionSeparator)
	transcript = append(transcript, serverName...)
	transcript = append(transcript, sessionSeparator)
	transcript = append(transcript, serverPublic...)
	transcript = append(transcript, sessionSeparator)
	transcript = append(transcript, clientName...)
	transcript = append(transcript, sessionSeparator)
	transcript = append(transcript, clientPublic...)

	integrity := hmac.New(sha256.New, integrityKey)
	_, _ = integrity.Write(transcript)
	integrityDigest := integrity.Sum(nil)

	// serverId is 25 bytes of HMAC-SHA256 over both public keys, base32hex.
	auth := hmac.New(sha256.New, authKey)
	_, _ = auth.Write(serverPublic)
	_, _ = auth.Write([]byte{sessionSeparator})
	_, _ = auth.Write(clientPublic)
	authSum := auth.Sum(nil)
	serverID := Base32Hex(authSum[:sessionServerIDBytes])

	ivRandom := newJavaRandom(javaArrayHash(integrityDigest))
	serverToClientIV := make([]byte, 16)
	clientToServerIV := make([]byte, 16)
	ivRandom.nextBytes(serverToClientIV)
	ivRandom.nextBytes(clientToServerIV)

	return &SessionKeys{
		ServerToClientKey: serverToClientKey,
		ServerToClientIV:  serverToClientIV,
		ClientToServerKey: clientToServerKey,
		ClientToServerIV:  clientToServerIV,
		IntegrityDigest:   integrityDigest,
		ServerID:          serverID,
	}, nil
}

// Base32Hex encodes whole 5 byte groups with RFC 4648 base32 extended hex,
// without padding. Bytes left over from an incomplete group are dropped,
// matching vanilla's implementation.
func Base32Hex(data []byte) string {
	var b strings.Builder
	b.Grow(len(data) / 5 * 8)
	for i := 0; i+5 <= len(data); i += 5 {
		var group uint64
		for j := 0; j < 5; j++ {
			group = group<<8 | uint64(data[i+j])
		}
		for shift := 35; shift >= 0; shift -= 5 {
			b.WriteByte(sessionBase32Hex[(group>>uint(shift))&0x1f])
		}
	}
	return b.String()
}

// javaRandom reproduces java.util.Random, which vanilla uses to expand the
// integrity digest into the two CFB8 IVs.
type javaRandom struct {
	seed uint64
}

const (
	javaRandomMultiplier = 0x5DEECE66D
	javaRandomAddend     = 0xB
	javaRandomMask       = 1<<48 - 1
)

// newJavaRandom mirrors Random(int): the int seed is sign-extended to a long
// before the XOR, so negative seeds set bits 32..47 of the initial state.
func newJavaRandom(seed int32) *javaRandom {
	return &javaRandom{seed: (uint64(int64(seed)) ^ javaRandomMultiplier) & javaRandomMask}
}

func (r *javaRandom) next(bits uint) int32 {
	r.seed = (r.seed*javaRandomMultiplier + javaRandomAddend) & javaRandomMask
	return int32(uint32(r.seed >> (48 - bits)))
}

// nextBytes fills b the way Random.nextBytes does: one next(32) per four
// bytes, low byte first.
func (r *javaRandom) nextBytes(b []byte) {
	for i := 0; i < len(b); {
		rnd := r.next(32)
		n := len(b) - i
		if n > 4 {
			n = 4
		}
		for j := 0; j < n; j++ {
			b[i+j] = byte(rnd)
			rnd >>= 8
		}
		i += n
	}
}

// javaArrayHash is Arrays.hashCode(byte[]): signed bytes, int32 wraparound.
func javaArrayHash(b []byte) int32 {
	var h int32 = 1
	for _, v := range b {
		h = 31*h + int32(int8(v))
	}
	return h
}
