package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/internal/middleware"
	"cloudenest_go/internal/service"
	"cloudenest_go/internal/service/contract"
	"github.com/gin-gonic/gin"
)

func (h *FileHandler) tryFilePage(c *gin.Context, recycle bool) bool {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		writeFilePageError(c, filepage.ErrQuery)
		return true
	}
	if _, requested := values["cursor_mode"]; !requested {
		return false
	}
	c.Header("Cache-Control", "no-store")
	query, token, err := parseFilePage(values, recycle)
	if err != nil {
		writeFilePageError(c, err)
		return true
	}
	uid := c.GetInt64(middleware.ContextUserIDKey)
	scope, err := query.Scope()
	if err != nil {
		writeFilePageError(c, err)
		return true
	}
	codec, err := filepage.NewCodec(h.Cfg.JWTSecret)
	if err != nil {
		writeFilePageError(c, err)
		return true
	}
	after := filepage.Checkpoint{}
	if token != "" {
		after, err = codec.Open(token, uid, scope, time.Now())
		if err != nil {
			writeFilePageError(c, err)
			return true
		}
	}
	result, err := h.Svc.ListFilePage(c.Request.Context(), uid, query, after)
	if err != nil {
		writeFilePageError(c, err)
		return true
	}
	next := ""
	if result.HasMore {
		next, err = codec.Seal(uid, scope, result.Checkpoint, time.Now())
		if err != nil {
			writeFilePageError(c, err)
			return true
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": result.Items, "pagination": gin.H{
		"mode": "keyset-v1", "has_more": result.HasMore, "next_cursor": next,
	}})
	return true
}

func parseFilePage(values url.Values, recycle bool) (filepage.Query, string, error) {
	query := filepage.Query{RecycleBin: recycle, Limit: filepage.DefaultLimit, Sort: "name"}
	allowed := map[string]bool{"cursor_mode": true, "limit": true, "parent_id": true, "sort": true,
		"order": true, "name": true, "directories_only": true, "cursor": true}
	for key, items := range values {
		if !allowed[key] || len(items) != 1 {
			return query, "", filepage.ErrQuery
		}
	}
	if values.Get("cursor_mode") != "1" {
		return query, "", filepage.ErrQuery
	}
	var err error
	if value, ok := values["parent_id"]; ok {
		query.ParentID, err = strconv.ParseInt(value[0], 10, 64)
		if err != nil {
			return query, "", filepage.ErrQuery
		}
	}
	if value, ok := values["limit"]; ok {
		query.Limit, err = strconv.Atoi(value[0])
		if err != nil {
			return query, "", filepage.ErrQuery
		}
	}
	if value, ok := values["sort"]; ok {
		query.Sort = value[0]
	}
	if value, ok := values["order"]; ok {
		if value[0] != "asc" && value[0] != "desc" {
			return query, "", filepage.ErrQuery
		}
		query.Descending = value[0] == "desc"
	}
	if value, ok := values["directories_only"]; ok {
		if value[0] != "0" && value[0] != "1" {
			return query, "", filepage.ErrQuery
		}
		query.DirectoriesOnly = value[0] == "1"
	}
	query.Name = values.Get("name")
	token := values.Get("cursor")
	if len(token) > filepage.MaxCursorBytes {
		return query, "", filepage.ErrCursor
	}
	return query, token, query.Validate()
}

func writeFilePageError(c *gin.Context, err error) {
	c.Header("Cache-Control", "no-store")
	switch {
	case errors.Is(err, filepage.ErrQuery):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file listing query", "code": "file_page_query_invalid"})
	case errors.Is(err, filepage.ErrCursor):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file listing cursor", "code": "file_page_cursor_invalid"})
	case errors.Is(err, filepage.ErrExpired), errors.Is(err, filepage.ErrChanged):
		c.JSON(http.StatusConflict, gin.H{"error": "file listing changed; refresh the directory", "code": "file_listing_changed"})
	case errors.Is(err, service.ErrFilePermissionDenied), errors.Is(err, contract.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "permission denied"})
	case errors.Is(err, filepage.ErrRequiresPagination):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "directory requires paginated listing", "code": "file_listing_requires_pagination"})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "file listing unavailable", "code": "file_listing_unavailable"})
	}
}
