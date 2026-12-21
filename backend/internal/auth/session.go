package auth

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const (
	CookieName  = "tw_session"
	sessionSalt = "tidalwave-session"
)

type SessionCodec struct {
	key []byte
}

func NewSessionCodec(secret string) *SessionCodec {
	// itsdangerous URLSafeSerializer defaults: key_derivation="django-concat", digest_method=sha1.
	sum := sha1.Sum([]byte(sessionSalt + "signer" + secret))
	return &SessionCodec{key: sum[:]}
}

func (c *SessionCodec) sign(payload string) string {
	mac := hmac.New(sha1.New, c.key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (c *SessionCodec) Encode(userID int) string {
	raw := fmt.Sprintf(`{"uid":%d}`, userID)
	payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
	return payload + "." + c.sign(payload)
}

func (c *SessionCodec) Decode(token string) (int, bool) {
	if token == "" {
		return 0, false
	}
	sep := strings.LastIndexByte(token, '.')
	if sep <= 0 || sep == len(token)-1 {
		return 0, false
	}
	payload := token[:sep]
	sig := token[sep+1:]

	expected := c.sign(payload)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return 0, false
	}

	compressed := false
	encoded := payload
	if strings.HasPrefix(encoded, ".") {
		compressed = true
		encoded = encoded[1:]
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return 0, false
	}
	if compressed {
		r, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			return 0, false
		}
		raw, err = io.ReadAll(r)
		r.Close()
		if err != nil {
			return 0, false
		}
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil {
		return 0, false
	}
	num, ok := data["uid"].(json.Number)
	if !ok {
		return 0, false
	}
	uid, err := num.Int64()
	if err != nil {
		return 0, false
	}
	return int(uid), true
}
