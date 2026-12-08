package codec

import (
	"crypto/aes"
	"crypto/cipher"
	cfb8 "github.com/Tnze/go-mc/net/CFB8"
	"io"
)

func NewDecryptReader(r io.Reader, secret []byte) (reader io.Reader, err error) {
	cfb, err := newCFB8FromSecret(secret, true)
	if err != nil {
		return nil, err
	}
	return &cipher.StreamReader{S: cfb, R: r}, nil
}

func NewEncryptWriter(w io.Writer, secret []byte) (wr io.Writer, err error) {
	cfb, err := newCFB8FromSecret(secret, false)
	if err != nil {
		return nil, err
	}
	return &cipher.StreamWriter{S: cfb, W: w}, nil
}

// NewDecryptReaderIV returns a reader that decrypts with its own key and IV,
// as Minecraft 26.4+ sessions use (one key/IV per direction) instead of
// deriving the IV from the key.
func NewDecryptReaderIV(r io.Reader, key, iv []byte) (reader io.Reader, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return &cipher.StreamReader{S: newCFB8(block, iv, true), R: r}, nil
}

// NewEncryptWriterIV returns a writer that encrypts with its own key and IV.
func NewEncryptWriterIV(w io.Writer, key, iv []byte) (wr io.Writer, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return &cipher.StreamWriter{S: newCFB8(block, iv, false), W: w}, nil
}

func newCFB8FromSecret(secret []byte, decrypt bool) (cipher.Stream, error) {
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	return newCFB8(block, secret, decrypt), nil
}

func newCFB8(c cipher.Block, iv []byte, decrypt bool) cipher.Stream {
	if decrypt {
		return cfb8.NewCFB8Decrypt(c, iv)
	} else {
		return cfb8.NewCFB8Encrypt(c, iv)
	}
}
