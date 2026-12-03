package filepage

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"cloudenest_go/model"
)

const DefaultLimit = 100
const MaxLimit = 200
const LegacyLimit = 10000
const Timeout = 5 * time.Second

var (
	ErrQuery              = errors.New("invalid file page query")
	ErrCursor             = errors.New("invalid file page cursor")
	ErrExpired            = errors.New("expired file page cursor")
	ErrChanged            = errors.New("file listing changed")
	ErrUnavailable        = errors.New("file listing unavailable")
	ErrRequiresPagination = errors.New("file listing requires pagination")
)

type Query struct {
	ParentID        int64  `json:"parent_id"`
	RecycleBin      bool   `json:"recycle_bin"`
	DirectoriesOnly bool   `json:"directories_only"`
	Name            string `json:"name"`
	Sort            string `json:"sort"`
	Descending      bool   `json:"descending"`
	Limit           int    `json:"limit"`
}

func (q Query) Validate() error {
	if q.ParentID < 0 || q.RecycleBin && q.ParentID != 0 || q.Limit < 1 || q.Limit > MaxLimit ||
		!utf8.ValidString(q.Name) || len(q.Name) > 1024 || utf8.RuneCountInString(q.Name) > 255 {
		return ErrQuery
	}
	switch q.Sort {
	case "name", "size", "modified":
		return nil
	default:
		return ErrQuery
	}
}

func (q Query) Scope() (string, error) {
	if err := q.Validate(); err != nil {
		return "", err
	}
	data, err := json.Marshal(q)
	if err != nil {
		return "", ErrUnavailable
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

type Checkpoint struct {
	UpperID int64  `json:"upper_id"`
	LastID  int64  `json:"last_id"`
	KeyHash string `json:"key_hash"`
}

func (p Checkpoint) Valid() bool {
	decoded, err := hex.DecodeString(p.KeyHash)
	return p.LastID > 0 && p.UpperID >= p.LastID && err == nil && len(decoded) == sha256.Size
}

// A cursor contains a hash of its last tuple, never a filename or raw timestamp.
// The next page resolves that row through the same current authorization scope.
func KeyHash(id int64, folder int8, key string) string {
	data := make([]byte, 9, 9+len(key))
	binary.BigEndian.PutUint64(data[:8], uint64(id))
	data[8] = byte(folder)
	data = append(data, key...)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

type Result struct {
	Items      []model.File
	HasMore    bool
	Checkpoint Checkpoint
}
