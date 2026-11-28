package pkcs12

import (
	"encoding/asn1"
	"errors"
	"os"
	"testing"
)

// mockPFX is nanci's committed mock A1 certificate (DER, password
// "mockdata"); the test reads it from the main module.
const mockPFX = "../../internal/foundation/cert/testdata/cert_a1_mock_70860312000150.pfx"

// TestDecodeChain_InnerBERAuthenticatedSafe pins the case only this fork
// handles: an indefinite length inside the MAC-authenticated content. The
// outer layers can be re-encoded before decoding, but these bytes cannot
// without breaking the MAC. Upstream v0.7.4 fails here with "indefinite
// length found (not DER)".
func TestDecodeChain_InnerBERAuthenticatedSafe(t *testing.T) {
	pfx := innerBERMock(t)

	_, cert, _, err := DecodeChain(pfx, "mockdata")
	if err != nil || cert == nil {
		t.Fatalf("DecodeChain = cert %v, err %v; want the certificate", cert != nil, err)
	}

	if _, _, _, err := DecodeChain(pfx, "wrong"); !errors.Is(err, ErrIncorrectPassword) {
		t.Errorf("wrong password: err = %v, want ErrIncorrectPassword", err)
	}
}

// innerBERMock rebuilds the mock with the AuthenticatedSafe SEQUENCE in
// indefinite-length form and a MAC computed over those bytes.
func innerBERMock(t *testing.T) []byte {
	t.Helper()
	der, err := os.ReadFile(mockPFX)
	if err != nil {
		t.Fatal(err)
	}
	pfx := new(pfxPdu)
	if _, err := asn1.Unmarshal(der, pfx); err != nil {
		t.Fatal(err)
	}
	var octets asn1.RawValue
	if _, err := asn1.Unmarshal(pfx.AuthSafe.Content.Bytes, &octets); err != nil {
		t.Fatal(err)
	}
	var authSafe asn1.RawValue
	if _, err := asn1.Unmarshal(octets.Bytes, &authSafe); err != nil {
		t.Fatal(err)
	}
	inner := append([]byte{0x30, 0x80}, authSafe.Bytes...)
	inner = append(inner, 0x00, 0x00)

	password, err := bmpStringZeroTerminated("mockdata")
	if err != nil {
		t.Fatal(err)
	}
	if err := computeMac(&pfx.MacData, inner, password); err != nil {
		t.Fatal(err)
	}

	version := marshal(t, 3)
	contentType := marshal(t, pfx.AuthSafe.ContentType)
	mac := marshal(t, pfx.MacData)
	content := tlv(t, asn1.ClassContextSpecific, 0, true, tlv(t, asn1.ClassUniversal, asn1.TagOctetString, false, inner))
	authSafeInfo := tlv(t, asn1.ClassUniversal, asn1.TagSequence, true, append(contentType, content...))
	body := append(append(version, authSafeInfo...), mac...)
	return tlv(t, asn1.ClassUniversal, asn1.TagSequence, true, body)
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tlv(t *testing.T, class, tag int, compound bool, body []byte) []byte {
	t.Helper()
	return marshal(t, asn1.RawValue{Class: class, Tag: tag, IsCompound: compound, Bytes: body})
}
