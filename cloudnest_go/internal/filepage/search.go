package filepage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

// SearchQuery is a separate cursor scope from a directory listing. ParentID=0
// means all currently readable active files, matching the legacy search scope.
type SearchQuery struct {
	ParentID  int64  `json:"parent_id"`
	Name      string `json:"name"`
	FileType  string `json:"file_type"`
	MediaKind string `json:"media_kind"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Limit     int    `json:"limit"`
}

func (q SearchQuery) Validate() error {
	if q.ParentID < 0 || q.Limit < 1 || q.Limit > MaxLimit || !utf8.ValidString(q.Name) || len(q.Name) > 1024 || utf8.RuneCountInString(q.Name) > 255 || len(q.FileType) > 50 || !utf8.ValidString(q.FileType) || q.FileType != strings.ToLower(strings.TrimSpace(q.FileType)) || (q.MediaKind != "" && q.MediaKind != "image" && q.MediaKind != "live_photo_motion") {
		return ErrQuery
	}
	var start, end time.Time
	var err error
	if q.StartTime != "" {
		start, err = time.Parse(time.RFC3339Nano, q.StartTime)
		if err != nil || len(q.StartTime) > 64 {
			return ErrQuery
		}
	}
	if q.EndTime != "" {
		end, err = time.Parse(time.RFC3339Nano, q.EndTime)
		if err != nil || len(q.EndTime) > 64 {
			return ErrQuery
		}
	}
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		return ErrQuery
	}
	return nil
}

func (q SearchQuery) Scope() (string, error) {
	if err := q.Validate(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return "", ErrUnavailable
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
