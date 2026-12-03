package filepage

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"time"
)

const cursorTTL = 15 * time.Minute
const MaxCursorBytes = 2048

type Codec struct{ key []byte }

type envelope struct {
	Version int        `json:"v"`
	UserID  int64      `json:"u"`
	Scope   string     `json:"s"`
	After   Checkpoint `json:"p"`
	Expires int64      `json:"e"`
}

func NewCodec(secret string) (*Codec, error) {
	return newCodec(secret, "cloudnest:file-page:v1")
}

func NewSearchCodec(secret string) (*Codec, error) {
	return newCodec(secret, "cloudnest:file-search:v1")
}

func newCodec(secret, purpose string) (*Codec, error) {
	if len(secret) < 32 {
		return nil, ErrUnavailable
	}
	key, err := sign([]byte(secret), []byte(purpose))
	if err != nil {
		return nil, ErrUnavailable
	}
	return &Codec{key: key}, nil
}

func (c *Codec) Seal(uid int64, scope string, after Checkpoint, now time.Time) (string, error) {
	if c == nil || len(c.key) != sha256.Size || uid <= 0 || len(scope) != 64 || !after.Valid() {
		return "", ErrUnavailable
	}
	data, err := json.Marshal(envelope{Version: 1, UserID: uid, Scope: scope, After: after, Expires: now.Add(cursorTTL).Unix()})
	if err != nil {
		return "", ErrUnavailable
	}
	mac, err := sign(c.key, data)
	if err != nil {
		return "", ErrUnavailable
	}
	token := base64.RawURLEncoding.EncodeToString(data) + "." + base64.RawURLEncoding.EncodeToString(mac)
	if len(token) > MaxCursorBytes {
		return "", ErrUnavailable
	}
	return token, nil
}

func (c *Codec) Open(token string, uid int64, scope string, now time.Time) (Checkpoint, error) {
	if c == nil || len(c.key) != sha256.Size {
		return Checkpoint{}, ErrUnavailable
	}
	if len(token) == 0 || len(token) > MaxCursorBytes {
		return Checkpoint{}, ErrCursor
	}
	for _, char := range token {
		if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.') {
			return Checkpoint{}, ErrCursor
		}
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return Checkpoint{}, ErrCursor
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if err != nil {
		return Checkpoint{}, ErrCursor
	}
	mac, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(mac) != sha256.Size {
		return Checkpoint{}, ErrCursor
	}
	expected, err := sign(c.key, data)
	if err != nil || !hmac.Equal(mac, expected) {
		return Checkpoint{}, ErrCursor
	}
	var payload envelope
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&payload) != nil || decoder.Decode(new(any)) != io.EOF ||
		payload.Version != 1 || uid <= 0 || payload.UserID != uid || payload.Scope != scope || !payload.After.Valid() {
		return Checkpoint{}, ErrCursor
	}
	if payload.Expires <= now.Unix() {
		return Checkpoint{}, ErrExpired
	}
	if payload.Expires > now.Add(cursorTTL+30*time.Second).Unix() {
		return Checkpoint{}, ErrCursor
	}
	return payload.After, nil
}

func sign(key, data []byte) ([]byte, error) {
	mac := hmac.New(sha256.New, key)
	if _, err := mac.Write(data); err != nil {
		return nil, err
	}
	return mac.Sum(nil), nil
}
