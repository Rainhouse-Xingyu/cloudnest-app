package filepage

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCursorAuthenticatesUserQueryCheckpointAndExpiry(t *testing.T) {
	codec, err := NewCodec(strings.Repeat("a", 48))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	query := Query{ParentID: 3, Sort: "name", Limit: 7, Name: "sensitive-filter-canary"}
	scope, err := query.Scope()
	if err != nil {
		t.Fatal(err)
	}
	after := Checkpoint{UpperID: 100, LastID: 20, KeyHash: KeyHash(20, 1, "sensitive-filename-canary")}
	token, err := codec.Seal(7, scope, after, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := codec.Open(token, 7, scope, now)
	if err != nil || got != after {
		t.Fatal("valid cursor did not round trip", err)
	}
	parts := strings.Split(token, ".")
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || strings.Contains(string(body), "sensitive-") {
		t.Fatal("cursor contains raw filename or filter", err)
	}
	otherQuery := query
	otherQuery.ParentID++
	otherScope, err := otherQuery.Scope()
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := NewCodec(strings.Repeat("b", 48))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, token, scope string
		uid                int64
		codec              *Codec
		now                time.Time
		want               error
	}{
		{"other-user", token, scope, 8, codec, now, ErrCursor},
		{"other-query", token, otherScope, 7, codec, now, ErrCursor},
		{"other-key", token, scope, 7, otherKey, now, ErrCursor},
		{"expired", token, scope, 7, codec, now.Add(16 * time.Minute), ErrExpired},
		{"future", token, scope, 7, codec, now.Add(-time.Hour), ErrCursor},
		{"changed-payload", base64.RawURLEncoding.EncodeToString(append(body, ' ')) + "." + parts[1], scope, 7, codec, now, ErrCursor},
		{"changed-signature", parts[0] + "." + strings.Repeat("A", 43), scope, 7, codec, now, ErrCursor},
		{"newline", token + "\n", scope, 7, codec, now, ErrCursor},
		{"extra-segment", token + ".A", scope, 7, codec, now, ErrCursor},
		{"overlong", strings.Repeat("A", MaxCursorBytes+1), scope, 7, codec, now, ErrCursor},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := test.codec.Open(test.token, test.uid, test.scope, test.now); !errors.Is(err, test.want) {
				t.Fatal("cursor rejection failed", err)
			}
		})
	}
}

func TestCursorAndPageInputFailClosed(t *testing.T) {
	if _, err := NewCodec("short"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("weak cursor key accepted")
	}
	for _, query := range []Query{
		{Sort: "name", Limit: 0}, {Sort: "name", Limit: MaxLimit + 1},
		{Sort: "name", Limit: 1, ParentID: -1}, {Sort: "name", Limit: 1, ParentID: 1, RecycleBin: true},
		{Sort: "unknown", Limit: 1}, {Sort: "name", Limit: 1, Name: strings.Repeat("中", 256)},
		{Sort: "name", Limit: 1, Name: string([]byte{0xff})},
	} {
		if query.Validate() == nil {
			t.Fatal("invalid page query accepted")
		}
	}
}
