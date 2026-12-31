package phone

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func NewCode() string {
	b := make([]byte, 26)
	_, _ = rand.Read(b)
	b[0] &= 7
	var s strings.Builder
	for i, x := range b {
		if i > 0 && i%5 == 0 && i < 25 {
			s.WriteByte('-')
		}
		s.WriteByte(alphabet[x&31])
	}
	return s.String()
}

func CleanCode(s string) string {
	s = strings.NewReplacer("O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(s))
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(alphabet, r) {
			return r
		}
		return -1
	}, s)
}

type channel struct {
	room string
	aead cipher.AEAD
}

func newChannel(code string) (*channel, error) {
	c := CleanCode(code)
	if len(c) != 26 {
		return nil, errors.New("not a pairing code")
	}
	key := sha256.Sum256([]byte("lune phone key v1:" + c))
	room := sha256.Sum256([]byte("lune phone room v1:" + c))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &channel{room: hex.EncodeToString(room[:16]), aead: g}, nil
}

func (c *channel) seal(kind string, v any) (string, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, 12, 12+len(plain)+16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(c.aead.Seal(nonce, nonce, plain, []byte(kind))), nil
}

func (c *channel) open(kind, d string, v any) error {
	b, err := base64.StdEncoding.DecodeString(d)
	if err != nil {
		return err
	}
	if len(b) < 12 {
		return errors.New("too short")
	}
	plain, err := c.aead.Open(nil, b[:12], b[12:], []byte(kind))
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, v)
}
