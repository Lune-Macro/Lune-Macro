package phone

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Sub struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
	Level    string `json:"level"`
}

var b64u = base64.RawURLEncoding

func unb64(s string) ([]byte, error) { return b64u.DecodeString(strings.TrimRight(s, "=")) }

var pushHosts = []string{"fcm.googleapis.com", "updates.push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

func validEndpoint(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") || u.User != nil {
		return false
	}
	for _, h := range pushHosts {
		if u.Hostname() == h || (h[0] == '.' && strings.HasSuffix(u.Hostname(), h)) {
			return true
		}
	}
	return false
}

func newVAPID() (string, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	return b64u.EncodeToString(k.Bytes()), nil
}

func vapidKey(priv string) (*ecdh.PrivateKey, error) {
	b, err := unb64(priv)
	if err != nil {
		return nil, err
	}
	return ecdh.P256().NewPrivateKey(b)
}

func vapidHeader(endpoint, priv string, now time.Time) (string, error) {
	k, err := vapidKey(priv)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	pub := k.PublicKey().Bytes()
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": "https://lune-macro.github.io"})
	unsigned := b64u.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64u.EncodeToString(claims)
	h := sha256.Sum256([]byte(unsigned))
	ek := &ecdsa.PrivateKey{D: new(big.Int).SetBytes(k.Bytes())}
	ek.Curve, ek.X, ek.Y = elliptic.P256(), new(big.Int).SetBytes(pub[1:33]), new(big.Int).SetBytes(pub[33:65])
	r, s, err := ecdsa.Sign(rand.Reader, ek, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + unsigned + "." + b64u.EncodeToString(sig) + ", k=" + b64u.EncodeToString(pub), nil
}

func encryptPush(s Sub, payload []byte) ([]byte, error) {
	pb, err := unb64(s.P256dh)
	if err != nil {
		return nil, err
	}
	auth, err := unb64(s.Auth)
	if err != nil {
		return nil, err
	}
	if len(auth) != 16 {
		return nil, errors.New("bad auth secret")
	}
	ua, err := ecdh.P256().NewPublicKey(pb)
	if err != nil {
		return nil, err
	}
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	secret, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, secret, auth, "WebPush: info\x00"+string(ua.Bytes())+string(asPub), 32)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return g.Seal(out, nonce, append(append([]byte{}, payload...), 2), nil), nil
}

var errGone = errors.New("the phone turned notifications off")

func sendPush(ctx context.Context, s Sub, vapid string, payload any, urgent bool) error {
	if !validEndpoint(s.Endpoint) {
		return errGone
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, err := encryptPush(s, plain)
	if err != nil {
		return err
	}
	auth, err := vapidHeader(s.Endpoint, vapid, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "3600")
	if urgent {
		req.Header.Set("Urgency", "high")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return errGone
	case resp.StatusCode >= 300:
		return fmt.Errorf("push service said %s", resp.Status)
	}
	return nil
}
