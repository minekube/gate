/* Minecraft login crypto over AWS-LC: RSA keygen/decrypt and AES-128-CFB8.
 * Stateless: the caller owns the key and the 16-byte CFB8 shift register. */
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include <openssl/aes.h>
#include <openssl/bn.h>
#include <openssl/bytestring.h>
#include <openssl/err.h>
#include <openssl/evp.h>
#include <openssl/mem.h>
#include <openssl/rsa.h>
#include <openssl/x509.h>

static int32_t put(uint8_t *der, int n, uint8_t *out, size_t cap) {
    int32_t r = -1;
    if (der != NULL && n > 0 && (size_t)n <= cap) { memcpy(out, der, (size_t)n); r = n; }
    if (der != NULL) { if (n > 0) OPENSSL_cleanse(der, (size_t)n); OPENSSL_free(der); }
    return r;
}

/* PKCS#1 private key DER. Returns its length or -1. */
int32_t gate_rsa_generate(uint32_t bits, uint8_t *out, size_t cap) {
    int32_t r = -1; uint8_t *der = NULL;
    RSA *rsa = RSA_new(); BIGNUM *e = BN_new();
    if (rsa && e && BN_set_word(e, RSA_F4) && RSA_generate_key_ex(rsa, (int)bits, e, NULL))
        { int n = i2d_RSAPrivateKey(rsa, &der); r = put(der, n, out, cap); }
    BN_free(e); RSA_free(rsa); ERR_clear_error();
    return r;
}

/* X.509 SubjectPublicKeyInfo DER, as the encryption request carries it. */
int32_t gate_rsa_public(const uint8_t *key, size_t key_len, uint8_t *out, size_t cap) {
    const uint8_t *p = key; uint8_t *der = NULL; int32_t r = -1;
    RSA *rsa = d2i_RSAPrivateKey(NULL, &p, (long)key_len);
    if (rsa) { int n = i2d_RSA_PUBKEY(rsa, &der); r = put(der, n, out, cap); }
    RSA_free(rsa); ERR_clear_error();
    return r;
}

/* PKCS#1 v1.5 decryption. Returns the plaintext length or -1. */
int32_t gate_rsa_decrypt(const uint8_t *key, size_t key_len, const uint8_t *in, size_t in_len,
                         uint8_t *out, size_t cap) {
    const uint8_t *p = key; int32_t r = -1;
    RSA *rsa = d2i_RSAPrivateKey(NULL, &p, (long)key_len);
    if (rsa && in_len == RSA_size(rsa) && cap >= RSA_size(rsa))
        r = RSA_private_decrypt((int)in_len, in, out, rsa, RSA_PKCS1_PADDING);
    RSA_free(rsa); ERR_clear_error();
    return r;
}

/* In-place CFB8 with a 16-byte key; iv is updated so calls chain. */
int32_t gate_cfb8(const uint8_t *key, size_t key_len, uint8_t *iv, size_t iv_len,
                  uint8_t *data, size_t len, uint32_t encrypt) {
    AES_KEY k; uint8_t block[16];
    if (key_len != 16 || iv_len != 16 || AES_set_encrypt_key(key, 128, &k) != 0) return -1;
    for (size_t i = 0; i < len; i++) {
        AES_encrypt(iv, block, &k);
        uint8_t in = data[i], c = in ^ block[0];
        data[i] = c;
        memmove(iv, iv + 1, 15);
        iv[15] = encrypt ? c : in;
    }
    OPENSSL_cleanse(&k, sizeof k);
    return 0;
}
