# Local go-pkcs12 fork

This directory is based on `software.sslmate.com/src/go-pkcs12` v0.7.1 plus
the v0.7.2, v0.7.3 and v0.7.4 backports listed below, so its code matches
v0.7.4 apart from the local changes this file describes.
The upstream BSD license is preserved in `LICENSE`.

## Backports from v0.7.2, v0.7.3 and v0.7.4

The local `replace` hides this module from `govulncheck`, so upstream security
fixes must be ported by hand. Ported so far, from
https://github.com/SSLMate/go-pkcs12:

- v0.7.2 (GO-2026-5052): `03c441f` "[Security fix] Reject PBMAC1 keys that
  are too short", `be1f487` "Improve the too-short PBMAC1 key error message"
  and the tests from `8d284f9` "Add tests for rejecting short PBMAC1 keys".
  `doMac` rejects a PBMAC1 `KeyLength` below 20 octets, which otherwise
  allows MAC forgery (same class as OpenSSL CVE-2026-34181).
- v0.7.3: `c0472ed` "Reject files with invalid IV lengths or
  excessively-long key lengths". `pbDecrypterFor` rejects a PBES2 IV whose
  length is not the AES block size (it used to panic in
  `cipher.NewCBCDecrypter`), and `doMac` rejects a PBMAC1 `KeyLength` above
  64 octets.
- v0.7.4 (tag commit `0bb5b30`, 2026-10-10): `makePBES2Parameters` writes an
  explicit NULL parameter in the PBKDF2 PRF AlgorithmIdentifier (RFC 8018
  A.2), plus the test `TestMakePBES2ParametersPrfHasNullParameter`.
  BoringSSL rejects files that omit it. This is an encoder fix; nanci only
  decodes, so it is ported for parity, not for a vulnerability.

`mac.go` and `crypto.go` match v0.7.4 except for the fork's
`Data() ([]byte, error)` change, which lets `encryptedContentInfo` return the
constructed (BER) encrypted content it reassembles. `mac_test.go`, `crypto_test.go` and
`testdata/pbmac1-short-key-bypass.txt` carry only the upstream tests for these
fixes; `testDecryptable` follows the fork's `Data() ([]byte, error)` signature.

Nanci needs to decode valid PKCS#12 files that use BER indefinite lengths,
including BER inside the MAC-authenticated `AuthenticatedSafe`. Upstream uses
Go's DER-only `encoding/asn1` decoder. Checked again on 2026-10-17 against
v0.7.4: it still fails with "indefinite length found (not DER)" on the mock
certificate with BER inside the authenticated content, which this fork decodes.

Upstream is DER-only on purpose: its package comment says so because
`encoding/asn1` only supports DER, and the maintainer closed the BER requests
(https://github.com/SSLMate/go-pkcs12/issues/13, /issues/25, /issues/27) with
that answer. On 2026-11-28 upstream `master` was still the v0.7.4 tag commit
`0bb5b30` (`git ls-remote https://github.com/SSLMate/go-pkcs12`), so the fork
stays (nanci issue #4). `TestDecodeChain_InnerBERAuthenticatedSafe` pins the
case only the fork handles. Watch https://github.com/SSLMate/go-pkcs12/pull/81
(a cap on the KDF iteration count, issue #80, open on 2026-11-28): port it
when it lands.

The local change normalizes supported BER forms immediately before each ASN.1
unmarshal. The original authenticated payload remains unchanged until
`verifyMac` validates it. MAC failures are never ignored, and `MacData` is
never removed.

## Byte-slice password entry point

Nanci clears certificate passwords from memory after use (issue #10). Go
strings are immutable and cannot be zeroed, so the password must never be
converted to a `string`. Upstream only exposes string passwords.

`password-bytes.go` adds `DecodeChainBytes(pfxData, password []byte)`, the
`[]byte` counterpart of `DecodeChain`. It encodes the password with
`bmpStringBytesZeroTerminated`, the `[]byte` counterpart of
`bmpStringZeroTerminated`, zeroes that intermediate BMP buffer before
returning, and never modifies the caller's password slice — zeroing the
password itself stays the caller's job.

The only change this requires in upstream files is in `pkcs12.go`: the body of
`DecodeChain` was moved verbatim into an unexported `decodeChain(pfxData,
encodedPassword []byte)`, which both entry points call once the password is
BMP-encoded. `DecodeChain` keeps its upstream signature and behaviour.

Key derivation inside the package (`pbkdf`, `pbDecrypt`) still leaves derived
keys and IVs in memory; only the password path is covered.

When updating upstream:

1. Replace the upstream source files while retaining `ber.go`, `password-bytes.go`,
   their tests, this file, the `unmarshal` normalization call in `pkcs12.go`,
   the `Data() ([]byte, error)` change, and the `DecodeChain`/`decodeChain`
   split. Once the new base includes v0.7.4, drop the backport section above.
2. Review upstream changes to `unmarshal`, `getSafeContents`, `verifyMac`,
   `DecodeChain`, and `bmpString`. If `bmpString` changes, mirror the change in
   `bmpStringBytes` — `password-bytes_test.go` asserts the two agree.
3. Run the root certificate tests, the fork tests, and the optional external
   certificate acceptance test.

Because `govulncheck` cannot see this fork, check upstream releases and the
Go vulnerability database for `software.sslmate.com/src/go-pkcs12` by hand.
