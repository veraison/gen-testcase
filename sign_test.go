// Copyright 2026 Contributors to the Veraison project.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cose "github.com/veraison/go-cose"
)

func toJWK(t *testing.T, key crypto.Signer, params map[string]any) []byte {
	t.Helper()

	k, err := jwk.Import[jwk.Key](key)
	require.NoError(t, err)
	for name, value := range params {
		require.NoError(t, k.Set(name, value))
	}
	j, err := json.Marshal(k)
	require.NoError(t, err)

	return j
}

func ecKey(t *testing.T, curve elliptic.Curve) crypto.Signer {
	t.Helper()

	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	require.NoError(t, err)

	return key
}

func Test_coseSignerFromJWK(t *testing.T) {
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	testCases := []struct {
		title string
		jwk   []byte
		alg   cose.Algorithm
		err   string
	}{
		{
			title: "EC P-256",
			jwk:   toJWK(t, ecKey(t, elliptic.P256()), nil),
			alg:   cose.AlgorithmES256,
		},
		{
			title: "EC P-384",
			jwk:   toJWK(t, ecKey(t, elliptic.P384()), nil),
			alg:   cose.AlgorithmES384,
		},
		{
			title: "EC P-521",
			jwk:   toJWK(t, ecKey(t, elliptic.P521()), nil),
			alg:   cose.AlgorithmES512,
		},
		{
			title: "Ed25519",
			jwk:   toJWK(t, edKey, nil),
			alg:   cose.AlgorithmEdDSA,
		},
		{
			title: "RSA PS256",
			jwk:   toJWK(t, rsaKey, map[string]any{"alg": "PS256"}),
			alg:   cose.AlgorithmPS256,
		},
		{
			title: "RSA PS384",
			jwk:   toJWK(t, rsaKey, map[string]any{"alg": "PS384"}),
			alg:   cose.AlgorithmPS384,
		},
		{
			title: "RSA PS512",
			jwk:   toJWK(t, rsaKey, map[string]any{"alg": "PS512"}),
			alg:   cose.AlgorithmPS512,
		},
		{
			title: "RSA unsupported algorithm",
			jwk:   toJWK(t, rsaKey, map[string]any{"alg": "RS256"}),
			err:   `unknown RSA algorithm "RS256"`,
		},
		{
			title: "RSA no algorithm",
			jwk:   toJWK(t, rsaKey, nil),
			err:   "JWK algorithm is invalid",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			signer, err := coseSignerFromJWK(tc.jwk)
			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.alg, signer.Algorithm())
		})
	}
}

func Test_getKidFromJWK(t *testing.T) {
	testCases := []struct {
		title string
		jwk   string
		kid   string
	}{
		{
			title: "key ID",
			jwk:   `{"kty":"oct","k":"AA","kid":"my-key"}`,
			kid:   hex.EncodeToString([]byte("my-key")),
		},
		{
			title: "no key ID",
			jwk:   `{"kty":"oct","k":"AA"}`,
			kid:   "c6834aa250823b0a375fc6a729248940a322954a4d316d8a42fe8c77c39c74bd",
		},
		{
			title: "empty key ID",
			jwk:   `{"kty":"oct","k":"AA","kid":""}`,
			kid:   "c6834aa250823b0a375fc6a729248940a322954a4d316d8a42fe8c77c39c74bd",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			kid, err := getKidFromJWK([]byte(tc.jwk))
			require.NoError(t, err)
			assert.Equal(t, tc.kid, hex.EncodeToString(kid))
		})
	}
}

func Test_sign(t *testing.T) {
	signer, err := coseSignerFromJWK(toJWK(t, ecKey(t, elliptic.P256()), nil))
	require.NoError(t, err)

	testCases := []struct {
		title   string
		signer  cose.Signer
		meta    []byte
		headers cose.ProtectedHeader
		err     string
	}{
		{
			title:  "with meta",
			signer: signer,
			meta:   []byte("meta"),
			headers: cose.ProtectedHeader{
				cose.HeaderLabelAlgorithm:   cose.AlgorithmES256,
				cose.HeaderLabelContentType: "application/rim+cbor",
				cose.HeaderLabelKeyID:       []byte("my-key"),
				HeaderLabelMeta:             []byte("meta"),
			},
		},
		{
			title:  "without meta",
			signer: signer,
			headers: cose.ProtectedHeader{
				cose.HeaderLabelAlgorithm:   cose.AlgorithmES256,
				cose.HeaderLabelContentType: "application/rim+cbor",
				cose.HeaderLabelKeyID:       []byte("my-key"),
			},
		},
		{
			title: "no signer",
			err:   "nil signer",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			out, err := sign([]byte("payload"), tc.meta, "application/rim+cbor", []byte("my-key"), tc.signer)
			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)

			var msg cose.Sign1Message
			require.NoError(t, msg.UnmarshalCBOR(out))
			assert.Equal(t, []byte("payload"), msg.Payload)
			assert.Equal(t, tc.headers, msg.Headers.Protected)
		})
	}
}
