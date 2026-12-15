package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// A browser cannot pin a POST to its preflight connection. Bind the body to
// this listener instead, even when the same review resumes at the same URL.
// This does not authenticate the original page or the submitter.
func newPresentation(store *review.Store, meta session.Presentation) (*presentation, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	meta.SubmissionKey = base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	return &presentation{store: store, meta: meta, privateKey: key}, nil
}

// Uncompressed P-256 client point, GCM nonce, encrypted JSON and GCM tag.
const (
	clientPointSize  = 65
	envelopeOverhead = clientPointSize + 12 + 16
)

func (p *presentation) openSubmission(wire []byte) ([]byte, error) {
	if len(wire) < envelopeOverhead {
		return nil, errors.New("short submission envelope")
	}
	client, err := ecdh.P256().NewPublicKey(wire[:clientPointSize])
	if err != nil {
		return nil, err
	}
	secret, err := p.privateKey.ECDH(client)
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	// Open consumes the browser's 12-byte nonce prefix.
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	sealed := wire[clientPointSize:]
	return gcm.Open(sealed[:0], nil, sealed, nil)
}
