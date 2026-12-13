package source

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"os"
	"strings"
)

// Only send the algorithm and the public blob to instance metadata. In
// particular, do not forward comments, authorized_keys options or extra lines.
func ycReadPublicKey(path string) (string, error) {
	const maxKey = 16 << 10
	invalid := errors.New("expected a single OpenSSH Ed25519, RSA (2048+ bits) or ECDSA public key")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxKey {
		return "", invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", invalid
	}
	defer f.Close()
	if current, err := f.Stat(); err != nil || !os.SameFile(info, current) {
		return "", invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxKey+1))
	line := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if err != nil || len(data) > maxKey || strings.ContainsAny(line, "\r\n\x00") {
		return "", invalid
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", invalid
	}
	blob, err := base64.StdEncoding.Strict().DecodeString(fields[1])
	if err != nil || !ycPublicBlob(fields[0], blob) {
		return "", invalid
	}
	return fields[0] + " " + fields[1], nil
}

func ycPublicBlob(algorithm string, blob []byte) bool {
	// SSH wire strings (including positive mpints) are length-prefixed.
	field := func() []byte {
		if len(blob) < 4 || uint64(binary.BigEndian.Uint32(blob)) > uint64(len(blob)-4) {
			return nil
		}
		n := int(binary.BigEndian.Uint32(blob)) + 4
		value := blob[4:n]
		blob = blob[n:]
		return value
	}
	if string(field()) != algorithm {
		return false
	}
	first := field()
	if algorithm == "ssh-ed25519" {
		return len(first) == ed25519.PublicKeySize && len(blob) == 0
	}
	second := field()
	if len(first) == 0 || len(second) == 0 || len(blob) != 0 {
		return false
	}
	if algorithm == "ssh-rsa" {
		e, n := new(big.Int).SetBytes(first), new(big.Int).SetBytes(second)
		return first[0] < 128 && second[0] < 128 && e.BitLen() >= 2 && e.BitLen() <= 31 &&
			e.Bit(0) == 1 && n.BitLen() >= 2048 && n.Bit(0) == 1
	}
	curve := map[string]ecdh.Curve{"nistp256": ecdh.P256(), "nistp384": ecdh.P384(), "nistp521": ecdh.P521()}[string(first)]
	if curve == nil || algorithm != "ecdsa-sha2-"+string(first) {
		return false
	}
	_, err := curve.NewPublicKey(second)
	return err == nil
}
