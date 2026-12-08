package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"testing"

	cfb8 "github.com/Tnze/go-mc/net/CFB8"
)

func TestBase32Hex(t *testing.T) {
	for _, x := range []struct {
		in   []byte
		want string
	}{
		{nil, ""},
		{[]byte("fooba"), "CPNMUOJ1"},
		{make([]byte, 10), "0000000000000000"},
		{bytes.Repeat([]byte{0xFF}, 5), "VVVVVVVV"},
		// Vanilla only encodes whole 5 byte groups; trailing bytes are dropped.
		{[]byte("foobarbaz"), "CPNMUOJ1"},
	} {
		if got := Base32Hex(x.in); got != x.want {
			t.Errorf("Base32Hex(%x) = %q, want %q", x.in, got, x.want)
		}
	}
}

func TestDeriveServerSideKnownAnswers(t *testing.T) {
	const plaintext = "Velocity 26.4 known answer"

	for _, x := range []struct {
		name       string
		serverName string
		clientName string
		protocol   int
		salt       int64
		auth       bool
		serverPriv string
		serverPub  string
		clientPub  string
		digest     string
		serverID   string
		s2cKey     string
		c2sKey     string
		s2cIV      string
		c2sIV      string
		s2cCipher  string
		c2sCipher  string
	}{
		{
			name:       "authenticated",
			serverName: "server",
			clientName: "Notch",
			protocol:   1073742174,
			salt:       81985529216486895,
			auth:       true,
			serverPriv: "302e020100300506032b656e042204205478c5613ba5000d00189e7f8daaf69f92294f8cd2cbf552f618108edc7958db",
			serverPub:  "302a300506032b656e0321009ae55a19e16e7cca1090d28a0a0bfdf3f6520baa21396b47f6c5d674a5223700",
			clientPub:  "302a300506032b656e0321000c3663bd4d628c6631ddced483ebb76e191ef4fde62c542d8b2c188f2879296b",
			digest:     "3eefb2ea1d95bb3bd207aa58f9a88b945f48be3e53e495c48c8efac18d9d6360",
			serverID:   "0TE8IQADBPBPAVDLKLA1GAB3RV2I4SMO70PVR0KT",
			s2cKey:     "3c66b44c0119a5559cc5b953c65f4a3e",
			c2sKey:     "2c2b3e679fc77fe1b5a8e5d2664357be",
			s2cIV:      "5a1715088275f81730b426785b2fdfd3",
			c2sIV:      "ac4217eb7a356e779a4f3003b45f6c56",
			s2cCipher:  "81fb4e4676a3b50bfbb87fd71a057e43e332065b238d2b3db420",
			c2sCipher:  "56c76158ed4885db198b9fc2700773d6ebe4367bf88337e22ece",
		},
		{
			name:       "unauthenticated",
			serverName: "server",
			clientName: "jeb_",
			protocol:   778,
			salt:       -6066532066870390270,
			auth:       false,
			serverPriv: "302e020100300506032b656e0422042086a5435e64e5147b0b69c2196f8487bf38c712565899d24b422805e7a265a617",
			serverPub:  "302a300506032b656e032100613def833aa695f6230f4af2aff7b04a2808d9dbfe72f7abd5a62e1bbc9cae1e",
			clientPub:  "302a300506032b656e032100c7e04f4d9e5fc4a8be68ef5cc5fd3284d2b2979fd65eee51c662750daff4912a",
			digest:     "4687badc15ec05eba3e9d58bf374f9f58a81d2b33104ccf96c64eb0fe7693c95",
			serverID:   "7CVI49CH73VC35CK9GSSPT1SKODQMFNMIPUDHB2R",
			s2cKey:     "bfc18072ffc000dfc11d396e152eb3ff",
			c2sKey:     "cb01a8fcd46a15435ecab7f39b4dcee5",
			s2cIV:      "d9c89dcf53074fdc8ca632eeb89e73f1",
			c2sIV:      "33795b90bd6bc2b1798aa680a0d814a8",
			s2cCipher:  "2910000c58f24830980113b3d63bee8cdfde90fd0ecfb30dfc6d",
			c2sCipher:  "fe87bd0aa8e81ab37a6e79d10d98de94604db18c6321e6d03fc6",
		},
	} {
		t.Run(x.name, func(t *testing.T) {
			serverKey := mustParsePKCS8(t, x.serverPriv)
			clientKey := mustParsePublicKey(t, x.clientPub)

			// The public key derived from the vector's private key must be
			// the one the vector was generated with.
			if got := mustEncodePublicKey(t, serverKey.PublicKey()); got != x.serverPub {
				t.Fatalf("server public key = %x, want %s", got, x.serverPub)
			}

			keys, err := DeriveSessionKeysServerSide(serverKey, x.serverName, clientKey, x.clientName, x.protocol, x.salt, x.auth)
			if err != nil {
				t.Fatalf("DeriveSessionKeysServerSide() error = %v", err)
			}

			assertHex(t, "IntegrityDigest", keys.IntegrityDigest, x.digest)
			if keys.ServerID != x.serverID {
				t.Errorf("ServerID = %q, want %q", keys.ServerID, x.serverID)
			}
			assertHex(t, "ServerToClientKey", keys.ServerToClientKey, x.s2cKey)
			assertHex(t, "ClientToServerKey", keys.ClientToServerKey, x.c2sKey)
			assertHex(t, "ServerToClientIV", keys.ServerToClientIV, x.s2cIV)
			assertHex(t, "ClientToServerIV", keys.ClientToServerIV, x.c2sIV)

			if got := hex.EncodeToString(cfb8Encrypt(t, keys.ServerToClientKey, keys.ServerToClientIV, []byte(plaintext))); got != x.s2cCipher {
				t.Errorf("server->client ciphertext = %s, want %s", got, x.s2cCipher)
			}
			if got := hex.EncodeToString(cfb8Encrypt(t, keys.ClientToServerKey, keys.ClientToServerIV, []byte(plaintext))); got != x.c2sCipher {
				t.Errorf("client->server ciphertext = %s, want %s", got, x.c2sCipher)
			}

			// The same stream must decrypt back to the plaintext.
			want, err := hex.DecodeString(x.s2cCipher)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(cfb8Decrypt(t, keys.ServerToClientKey, keys.ServerToClientIV, want)); got != plaintext {
				t.Errorf("server->client plaintext = %q, want %q", got, plaintext)
			}
		})
	}
}

func TestParseSessionPublicKey(t *testing.T) {
	key, err := GenerateSessionKeyPair(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateSessionKeyPair() error = %v", err)
	}
	encoded, err := EncodeSessionPublicKey(key.PublicKey())
	if err != nil {
		t.Fatalf("EncodeSessionPublicKey() error = %v", err)
	}
	if len(encoded) != 44 {
		t.Errorf("encoded public key length = %d, want 44", len(encoded))
	}
	parsed, err := ParseSessionPublicKey(encoded)
	if err != nil {
		t.Fatalf("ParseSessionPublicKey() error = %v", err)
	}
	if !parsed.Equal(key.PublicKey()) {
		t.Error("parsed public key does not equal the original")
	}

	for _, garbage := range [][]byte{
		nil,
		{1, 2, 3},
		// A valid X.509 SubjectPublicKeyInfo, but for an RSA key.
		yggdrasilSessionPubKeyDER,
	} {
		if _, err := ParseSessionPublicKey(garbage); err == nil {
			t.Errorf("ParseSessionPublicKey(%x) expected error, got nil", garbage)
		}
	}
}

func TestSessionKeysShape(t *testing.T) {
	serverKey, err := GenerateSessionKeyPair(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientKey, err := GenerateSessionKeyPair(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := DeriveSessionKeysServerSide(serverKey, "server", clientKey.PublicKey(), "Notch", 778, 42, true)
	if err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]struct {
		b    []byte
		want int
	}{
		"ServerToClientKey": {keys.ServerToClientKey, 16},
		"ServerToClientIV":  {keys.ServerToClientIV, 16},
		"ClientToServerKey": {keys.ClientToServerKey, 16},
		"ClientToServerIV":  {keys.ClientToServerIV, 16},
		"IntegrityDigest":   {keys.IntegrityDigest, 32},
	} {
		if len(got.b) != got.want {
			t.Errorf("%s length = %d, want %d", name, len(got.b), got.want)
		}
	}

	if len(keys.ServerID) != 40 {
		t.Errorf("ServerID length = %d, want 40", len(keys.ServerID))
	}
	for i := 0; i < len(keys.ServerID); i++ {
		c := keys.ServerID[i]
		if !(c >= '0' && c <= '9') && !(c >= 'A' && c <= 'V') {
			t.Errorf("ServerID %q contains invalid base32hex character %q", keys.ServerID, c)
		}
	}

	if bytes.Equal(keys.ServerToClientKey, keys.ClientToServerKey) {
		t.Error("server->client and client->server keys are identical")
	}
	if bytes.Equal(keys.ServerToClientIV, keys.ClientToServerIV) {
		t.Error("server->client and client->server IVs are identical")
	}
}

func TestDeterministic(t *testing.T) {
	serverKey, err := GenerateSessionKeyPair(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientKey, err := GenerateSessionKeyPair(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a, err := DeriveSessionKeysServerSide(serverKey, "server", clientKey.PublicKey(), "Notch", 778, -1, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DeriveSessionKeysServerSide(serverKey, "server", clientKey.PublicKey(), "Notch", 778, -1, true)
	if err != nil {
		t.Fatal(err)
	}

	for name, pair := range map[string][2][]byte{
		"ServerToClientKey": {a.ServerToClientKey, b.ServerToClientKey},
		"ServerToClientIV":  {a.ServerToClientIV, b.ServerToClientIV},
		"ClientToServerKey": {a.ClientToServerKey, b.ClientToServerKey},
		"ClientToServerIV":  {a.ClientToServerIV, b.ClientToServerIV},
		"IntegrityDigest":   {a.IntegrityDigest, b.IntegrityDigest},
	} {
		if !bytes.Equal(pair[0], pair[1]) {
			t.Errorf("%s differs between runs", name)
		}
	}
	if a.ServerID != b.ServerID {
		t.Error("ServerID differs between runs")
	}
}

func mustParsePKCS8(t *testing.T, s string) *ecdh.PrivateKey {
	t.Helper()
	der, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	priv, ok := k.(*ecdh.PrivateKey)
	if !ok {
		t.Fatalf("expected *ecdh.PrivateKey, got %T", k)
	}
	return priv
}

func mustParsePublicKey(t *testing.T, s string) *ecdh.PublicKey {
	t.Helper()
	der, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ParseSessionPublicKey(der)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mustEncodePublicKey(t *testing.T, k *ecdh.PublicKey) string {
	t.Helper()
	der, err := EncodeSessionPublicKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(der)
}

func assertHex(t *testing.T, name string, got []byte, want string) {
	t.Helper()
	if h := hex.EncodeToString(got); h != want {
		t.Errorf("%s = %s, want %s", name, h, want)
	}
}

func cfb8Encrypt(t *testing.T, key, iv, plaintext []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(plaintext))
	cfb8.NewCFB8Encrypt(block, iv).XORKeyStream(out, plaintext)
	return out
}

func cfb8Decrypt(t *testing.T, key, iv, ciphertext []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(ciphertext))
	cfb8.NewCFB8Decrypt(block, iv).XORKeyStream(out, ciphertext)
	return out
}
