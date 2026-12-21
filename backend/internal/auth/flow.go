package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const (
	FlowCookie    = "tw_tidal_flow"
	PendingCookie = "tw_pending"
	FlowMaxAge    = 600
	PendingMaxAge = 1800
)

type FlowState struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	Intent   string `json:"intent"`
}

type PendingRegistration struct {
	TidalUserID string  `json:"tidal_user_id"`
	FirstName   *string `json:"first_name"`
}

type timedEnvelope[T any] struct {
	Data T     `json:"d"`
	Exp  int64 `json:"e"`
}

type FlowCodec struct {
	flowKey    []byte
	pendingKey []byte
	now        func() time.Time
}

func NewFlowCodec(secret string) *FlowCodec {
	fk := sha256.Sum256([]byte("tidalwave-flow:" + secret))
	pk := sha256.Sum256([]byte("tidalwave-pending:" + secret))
	return &FlowCodec{
		flowKey:    fk[:],
		pendingKey: pk[:],
		now:        time.Now,
	}
}

func (c *FlowCodec) EncodeFlow(state, verifier, intent string) (string, error) {
	return encodeTimed(c.flowKey, FlowState{State: state, Verifier: verifier, Intent: intent}, c.now().Unix()+FlowMaxAge)
}

func (c *FlowCodec) DecodeFlow(token string) (*FlowState, bool) {
	return decodeTimed[FlowState](c.flowKey, token, c.now().Unix())
}

func (c *FlowCodec) EncodePending(tidalUserID string, firstName *string) (string, error) {
	return encodeTimed(c.pendingKey, PendingRegistration{TidalUserID: tidalUserID, FirstName: firstName}, c.now().Unix()+PendingMaxAge)
}

func (c *FlowCodec) DecodePending(token string) (*PendingRegistration, bool) {
	return decodeTimed[PendingRegistration](c.pendingKey, token, c.now().Unix())
}

func encodeTimed[T any](key []byte, data T, exp int64) (string, error) {
	raw, err := json.Marshal(timedEnvelope[T]{Data: data, Exp: exp})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

func decodeTimed[T any](key []byte, token string, now int64) (*T, bool) {
	if token == "" {
		return nil, false
	}
	sep := strings.LastIndexByte(token, '.')
	if sep <= 0 || sep == len(token)-1 {
		return nil, false
	}
	payload := token[:sep]
	sig := token[sep+1:]

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return nil, false
	}

	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, false
	}
	var env timedEnvelope[T]
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false
	}
	if now > env.Exp {
		return nil, false
	}
	return &env.Data, true
}
