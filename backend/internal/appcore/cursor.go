package appcore

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
)

type Codec[T any] struct {
	Key      []byte
	Scope    string
	MaxBytes int
}

var raw = base64.RawURLEncoding.Strict()

func (c Codec[T]) sign(b []byte) []byte {
	m := hmac.New(sha256.New, c.Key)
	m.Write([]byte(c.Scope + "\x00"))
	m.Write(b)
	return m.Sum(nil)
}

func (c Codec[T]) Encode(value T) (string, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if len(b) > c.MaxBytes || len(c.Key) < 32 || c.Scope == "" {
		return "", Invalid()
	}
	return raw.EncodeToString(append(b, c.sign(b)...)), nil
}

func (c Codec[T]) Decode(s string) (T, error) {
	var v T
	if len(s) > raw.EncodedLen(c.MaxBytes+32) || strings.ContainsAny(s, "\r\n") || len(c.Key) < 32 || c.Scope == "" {
		return v, Invalid()
	}
	b, err := raw.DecodeString(s)
	n := len(b) - 32
	if err != nil || n <= 0 || !hmac.Equal(c.sign(b[:n]), b[n:]) || json.Unmarshal(b[:n], &v) != nil {
		return v, Invalid()
	}
	return v, nil
}
