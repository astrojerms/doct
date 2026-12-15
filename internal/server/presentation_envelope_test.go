//go:build darwin || linux

package server

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
)

func browserSubmissionKey(t *testing.T, s *site) *ecdh.PublicKey {
	t.Helper()
	w := request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 200)
	var view struct {
		Presentation struct {
			Key string `json:"submission_key"`
		} `json:"presentation"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(view.Presentation.Key)
	if err != nil || len(raw) != 65 {
		t.Fatal("missing or invalid browser presentation submission key")
	}
	key, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func sealReview(t *testing.T, recipient *ecdh.PublicKey, body string) []byte {
	t.Helper()
	client, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := client.ECDH(recipient)
	if err != nil {
		t.Fatal(err)
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	var nonce [12]byte
	rand.Read(nonce[:])
	wire := append(client.PublicKey().Bytes(), nonce[:]...)
	return gcm.Seal(wire, nonce[:], []byte(body), nil)
}

func sealedPost(s *site, wire []byte) *http.Request {
	r := httptest.NewRequest("POST", s.origin+"/api/review", bytes.NewReader(wire))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/octet-stream")
	return r
}

func TestPresentationEnvelopeListenerAndReplay(t *testing.T) {
	s := presentationSite(t, nil)
	key := browserSubmissionKey(t, s)
	other := presentationSite(t, nil)
	if !key.Equal(browserSubmissionKey(t, s)) || key.Equal(browserSubmissionKey(t, other)) {
		t.Fatal("submission key not scoped to one listener")
	}
	req := batchFor(getView(t, s))
	body := batchBody(t, req)
	wire := sealReview(t, key, body)
	before := sidecar(t, s)
	// The plaintext names the correct instance even in the wrong-key case:
	// the instance guard alone cannot protect a browser's request body.
	badTag := bytes.Clone(wire)
	badTag[len(badTag)-1] ^= 1
	for _, bad := range [][]byte{sealReview(t, browserSubmissionKey(t, other), body), badTag, wire[:64], make([]byte, 93), []byte(body)} {
		w := request(t, s, sealedPost(s, bad), 409)
		var problem map[string]string
		if json.Unmarshal(w.Body.Bytes(), &problem) != nil || len(problem) != 1 || strings.Contains(problem["error"], req.Note) {
			t.Fatalf("disclosed submission data or claimed a checked rejection: %s", w.Body)
		}
	}
	if sidecar(t, s) != before {
		t.Fatal("unopenable submission changed the review")
	}
	first := request(t, s, sealedPost(s, wire), 200)
	committed := sidecar(t, s)
	second := request(t, s, sealedPost(s, wire), 200)
	var receipt review.Receipt
	if json.Unmarshal(first.Body.Bytes(), &receipt) != nil || receipt.Cursor != 1 || receipt.SubmissionID != req.SubmissionID ||
		len(receipt.ThreadIDs) != 2 || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) || sidecar(t, s) != committed {
		t.Fatal("sealed retry did not replay exactly one committed batch")
	}
	if replay := submitBatch(t, s, req, 200); replay.Cursor != receipt.Cursor || replay.ThreadIDs[0] != receipt.ThreadIDs[0] || sidecar(t, s) != committed {
		t.Fatal("JSON and browser submissions did not reconcile the same operation")
	}
}

func TestPresentationEnvelopeBoundaries(t *testing.T) {
	s := presentationSite(t, nil)
	key := browserSubmissionKey(t, s)
	body := batchBody(t, batchFor(getView(t, s)))
	wire := sealReview(t, key, body)
	before := sidecar(t, s)
	r := sealedPost(s, wire)
	r.Header.Set("Origin", "https://other.test")
	request(t, s, r, 403)
	r = sealedPost(s, wire)
	r.Host = "other.test"
	request(t, s, r, 403)
	r = sealedPost(s, wire)
	r.Header.Add("Content-Type", "application/json")
	request(t, s, r, 415)
	r = sealedPost(s, wire)
	r.URL.Path = "/api/threads"
	request(t, s, r, 415)
	ordinary := newSite(t)
	request(t, ordinary, sealedPost(ordinary, wire), 404)
	for _, invalid := range []string{strings.Replace(body, `"start":0,`, "", 1), `{"note":"duplicate",` + body[1:], body + "{}"} {
		request(t, s, sealedPost(s, sealReview(t, key, invalid)), 400)
	}
	atLimit := body + strings.Repeat(" ", maxRequest-len(body))
	request(t, s, sealedPost(s, sealReview(t, key, atLimit+" ")), 413)
	if sidecar(t, s) != before {
		t.Fatal("rejected browser requests changed the review")
	}
	request(t, s, sealedPost(s, sealReview(t, key, atLimit)), 200)
}
