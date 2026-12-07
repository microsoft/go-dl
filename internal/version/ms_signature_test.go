// Copyright (c) Microsoft Corporation.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package version

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"testing"
)

func TestVerifyOpenPGPSignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("archive contents")
	hashedFields := []byte{4, 0, 1, 8, 0, 0}
	trailer := []byte{4, 0xff, 0, 0, 0, 6}
	hash := sha256.New()
	hash.Write(data)
	hash.Write(hashedFields)
	hash.Write(trailer)
	digest := hash.Sum(nil)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest)
	if err != nil {
		t.Fatal(err)
	}
	mpi := new(big.Int).SetBytes(sig)
	body := append(hashedFields, 0, 0, digest[0], digest[1])
	body = append(body, byte(mpi.BitLen()>>8), byte(mpi.BitLen()))
	body = append(body, mpi.Bytes()...)
	packet := append([]byte{0x89, byte(len(body) >> 8), byte(len(body))}, body...)
	armor := fmt.Sprintf("-----BEGIN PGP SIGNATURE-----\r\nVersion: test\r\n\r\n%s\r\n-----END PGP SIGNATURE-----\r\n", base64.StdEncoding.EncodeToString(packet))
	corrupt := append([]byte(nil), packet...)
	corrupt[len(corrupt)-1] ^= 1

	for _, tt := range []struct {
		name, data string
		signature  []byte
		wantErr    bool
	}{
		{"published armor format", string(data), []byte(armor), false},
		{"tampered archive", "different archive contents", []byte(armor), true},
		{"tampered RSA signature", string(data), corrupt, true},
		{"truncated packet", string(data), packet[:len(packet)-1], true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := verifyOpenPGPSignature(bytes.NewBufferString(tt.data), tt.signature, &key.PublicKey)
			if (err != nil) != tt.wantErr {
				t.Fatalf("verifyOpenPGPSignature: %v, want error %v", err, tt.wantErr)
			}
		})
	}
}
