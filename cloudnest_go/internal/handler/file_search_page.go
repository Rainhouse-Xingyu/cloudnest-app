package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/internal/middleware"
	"github.com/gin-gonic/gin"
)

func (h *FileHandler) trySearchPage(c *gin.Context) bool {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		writeSearchPageError(c, filepage.ErrQuery)
		return true
	}
	if _, ok := values["cursor_mode"]; !ok {
		return false
	}
	query, token, err := parseSearchPage(values)
	if err != nil {
		writeSearchPageError(c, err)
		return true
	}
	scope, err := query.Scope()
	if err != nil {
		writeSearchPageError(c, err)
		return true
	}
	codec, err := filepage.NewSearchCodec(h.Cfg.JWTSecret)
	if err != nil {
		writeSearchPageError(c, err)
		return true
	}
	uid := c.GetInt64(middleware.ContextUserIDKey)
	after := filepage.Checkpoint{}
	if token != "" {
		after, err = codec.Open(token, uid, scope, time.Now())
		if err != nil {
			writeSearchPageError(c, err)
			return true
		}
	}
	result, err := h.Svc.SearchFilePage(c.Request.Context(), uid, query, after)
	if err != nil {
		writeSearchPageError(c, err)
		return true
	}
	next := ""
	if result.HasMore {
		next, err = codec.Seal(uid, scope, result.Checkpoint, time.Now())
		if err != nil {
			writeSearchPageError(c, err)
			return true
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": result.Items, "media_kind": query.MediaKind, "pagination": gin.H{"mode": "keyset-v1", "limit": query.Limit, "has_more": result.HasMore, "next_cursor": next}})
	return true
}

func parseSearchPage(values url.Values) (filepage.SearchQuery, string, error) {
	q := filepage.SearchQuery{Limit: 50}
	allowed := map[string]bool{"cursor_mode": true, "cursor": true, "limit": true, "parent_id": true, "name": true, "file_type": true, "media_kind": true, "start_time": true, "end_time": true, "page": true}
	for key, items := range values {
		if !allowed[key] || len(items) != 1 {
			return q, "", filepage.ErrQuery
		}
	}
	if values.Get("cursor_mode") != "1" {
		return q, "", filepage.ErrQuery
	}
	if page, ok := values["page"]; ok && (page[0] != "1" || values.Get("cursor") != "") {
		return q, "", filepage.ErrQuery
	}
	var err error
	if v, ok := values["limit"]; ok {
		q.Limit, err = strconv.Atoi(v[0])
		if err != nil {
			return q, "", filepage.ErrQuery
		}
	}
	if v, ok := values["parent_id"]; ok {
		q.ParentID, err = strconv.ParseInt(v[0], 10, 64)
		if err != nil {
			return q, "", filepage.ErrQuery
		}
	}
	q.Name = strings.TrimSpace(values.Get("name"))
	q.FileType = strings.ToLower(strings.TrimSpace(values.Get("file_type")))
	q.MediaKind = strings.ToLower(strings.TrimSpace(values.Get("media_kind")))
	q.StartTime = strings.TrimSpace(values.Get("start_time"))
	q.EndTime = strings.TrimSpace(values.Get("end_time"))
	for _, value := range []*string{&q.StartTime, &q.EndTime} {
		if *value != "" {
			if len(*value) > 64 {
				return q, "", filepage.ErrQuery
			}
			at, err := time.Parse(time.RFC3339Nano, *value)
			if err != nil {
				return q, "", filepage.ErrQuery
			}
			*value = at.UTC().Format(time.RFC3339Nano)
		}
	}
	token := values.Get("cursor")
	if len(token) > filepage.MaxCursorBytes {
		return q, "", filepage.ErrCursor
	}
	return q, token, q.Validate()
}

func writeSearchPageError(c *gin.Context, err error) {
	c.Header("Cache-Control", "no-store")
	status, code, message := http.StatusServiceUnavailable, "file_search_unavailable", "file search unavailable"
	switch {
	case errors.Is(err, filepage.ErrQuery):
		status, code, message = 400, "file_search_query_invalid", "invalid file search query"
	case errors.Is(err, filepage.ErrCursor):
		status, code, message = 400, "file_search_cursor_invalid", "invalid file search cursor"
	case errors.Is(err, filepage.ErrExpired), errors.Is(err, filepage.ErrChanged):
		status, code, message = 409, "file_search_changed", "search results changed; refresh the search"
	case errors.Is(err, filepage.ErrRequiresPagination):
		status, code, message = 413, "file_search_requires_pagination", "search requires cursor pagination"
	}
	c.JSON(status, gin.H{"error": message, "code": code})
}
