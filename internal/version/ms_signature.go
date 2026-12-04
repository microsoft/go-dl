// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package version

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
)

//go:embed microsoft-managed-lang-compiler.asc
var microsoftSigningKey string

// MicrosoftSigningKey returns the pinned key in the forms used by the script generator.
func MicrosoftSigningKey() (string, *rsa.PublicKey, error) {
	armor := strings.ReplaceAll(microsoftSigningKey, "\r\n", "\n")
	packets, err := decodeOpenPGPArmor(armor, "PUBLIC KEY BLOCK")
	if err != nil {
		return "", nil, fmt.Errorf("decode Microsoft OpenPGP key: %w", err)
	}
	// The first packet is the pinned V4 RSA primary key (old-format, two-byte length).
	if len(packets) < 9 || packets[0] != 0x99 {
		return "", nil, fmt.Errorf("invalid Microsoft OpenPGP public key packet")
	}
	size := int(binary.BigEndian.Uint16(packets[1:3]))
	if size < 6 || size > len(packets)-3 || packets[3] != 4 || packets[8] != 1 {
		return "", nil, fmt.Errorf("expected a V4 RSA public key")
	}
	n, rest := readMPI(packets[9 : 3+size])
	e, rest := readMPI(rest)
	if len(n) != 256 || len(e) == 0 || len(e) > 3 || len(rest) != 0 {
		return "", nil, fmt.Errorf("invalid RSA public key parameters")
	}
	return armor, &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
}

func decodeOpenPGPArmor(armor, kind string) ([]byte, error) {
	armor = strings.ReplaceAll(strings.TrimSpace(armor), "\r\n", "\n")
	begin := "-----BEGIN PGP " + kind + "-----\n"
	end := "\n-----END PGP " + kind + "-----"
	if !strings.HasPrefix(armor, begin) || !strings.HasSuffix(armor, end) {
		return nil, fmt.Errorf("invalid OpenPGP %s armor", kind)
	}
	_, data, ok := strings.Cut(strings.TrimSuffix(armor, end), "\n\n")
	if !ok {
		return nil, fmt.Errorf("missing OpenPGP armor header separator")
	}
	// The optional armor CRC is not used for authentication; RSA verifies the payload.
	data, _, _ = strings.Cut(data, "\n=")
	return base64.StdEncoding.DecodeString(data)
}

func readMPI(data []byte) (value, rest []byte) {
	if len(data) < 2 {
		return nil, nil
	}
	size := (int(binary.BigEndian.Uint16(data[:2])) + 7) / 8
	if size == 0 || size > len(data)-2 {
		return nil, nil
	}
	return data[2 : 2+size], data[2+size:]
}

func verifyMicrosoftSignature(archive, signatureURL string) error {
	res, err := http.Get(signatureURL)
	if err != nil {
		return fmt.Errorf("download signature: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download signature: %s", res.Status)
	}
	// A detached signature for this key is less than 1 KiB.
	signature, err := io.ReadAll(io.LimitReader(res.Body, 1025))
	if err != nil {
		return fmt.Errorf("read signature: %w", err)
	}
	if len(signature) > 1024 {
		return fmt.Errorf("signature exceeds 1 KiB")
	}
	_, key, err := MicrosoftSigningKey()
	if err != nil {
		return err
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	return verifyOpenPGPSignature(file, signature, key)
}

func verifyOpenPGPSignature(data io.Reader, signature []byte, key *rsa.PublicKey) error {
	if len(signature) != 0 && signature[0] == '-' {
		var err error
		signature, err = decodeOpenPGPArmor(string(signature), "SIGNATURE")
		if err != nil {
			return fmt.Errorf("decode signature: %w", err)
		}
	}
	// Release signatures use one old-format V4 binary-document RSA/SHA-256 packet.
	if len(signature) < 13 || signature[0] != 0x89 || int(binary.BigEndian.Uint16(signature[1:3])) != len(signature)-3 {
		return fmt.Errorf("invalid OpenPGP signature packet")
	}
	body := signature[3:]
	if body[0] != 4 || body[1] != 0 || body[2] != 1 || body[3] != 8 {
		return fmt.Errorf("expected a V4 binary-document RSA/SHA-256 signature")
	}
	hashedEnd := 6 + int(binary.BigEndian.Uint16(body[4:6]))
	if hashedEnd+2 > len(body) {
		return fmt.Errorf("truncated OpenPGP hashed subpackets")
	}
	mpiStart := hashedEnd + 4 + int(binary.BigEndian.Uint16(body[hashedEnd:hashedEnd+2]))
	if mpiStart > len(body) {
		return fmt.Errorf("truncated OpenPGP unhashed subpackets or hash prefix")
	}
	mpi, rest := readMPI(body[mpiStart:])
	if len(mpi) == 0 || len(mpi) > key.Size() || len(rest) != 0 {
		return fmt.Errorf("invalid OpenPGP RSA signature")
	}
	rsaSignature := make([]byte, key.Size())
	copy(rsaSignature[len(rsaSignature)-len(mpi):], mpi)

	// OpenPGP signs the binary document followed by the hashed fields and V4 trailer.
	hash := sha256.New()
	if _, err := io.Copy(hash, data); err != nil {
		return err
	}
	var trailer [6]byte
	trailer[0], trailer[1] = 4, 0xff
	binary.BigEndian.PutUint32(trailer[2:], uint32(hashedEnd))
	hash.Write(body[:hashedEnd])
	hash.Write(trailer[:])
	digest := hash.Sum(nil)
	if digest[0] != body[mpiStart-2] || digest[1] != body[mpiStart-1] {
		return fmt.Errorf("OpenPGP signature hash prefix mismatch")
	}
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest, rsaSignature)
}
