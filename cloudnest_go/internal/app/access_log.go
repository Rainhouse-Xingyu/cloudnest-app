package app

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"
)

const accessRouteKey = "cloudnest.access_route"

// Gin sets FullPath to the registered template before invoking middleware.
// Never retain Request.URL.Path: unmatched URLs and arbitrary path parameters
// can contain credentials, file names or query text accidentally put in a path.
func accessRoute(c *gin.Context) {
	c.Set(accessRouteKey, c.FullPath())
}

func accessLog(p gin.LogFormatterParams) string {
	route, _ := p.Keys[accessRouteKey].(string)
	if route == "" {
		route = "unmatched"
	}
	method := p.Method
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
	default:
		method = "OTHER"
	}
	latency := max(p.Latency, 0)
	record := struct {
		Version       int     `json:"version"`
		Event         string  `json:"event"`
		Time          string  `json:"time_utc"`
		Method        string  `json:"method"`
		Route         string  `json:"route"`
		Status        int     `json:"status"`
		LatencyMillis float64 `json:"latency_ms"`
		ResponseBytes int     `json:"response_bytes"`
	}{
		Version: 1, Event: "http_access", Time: p.TimeStamp.UTC().Format(time.RFC3339Nano),
		Method: method, Route: route, Status: p.StatusCode,
		LatencyMillis: float64(latency) / float64(time.Millisecond), ResponseBytes: max(p.BodySize, 0),
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		// Keep the fallback fixed; neither formatter errors nor request data are
		// safe substitutes for a structured record. Current fields are primitives.
		return "{\"version\":1,\"event\":\"access_log_encoding_failed\"}\n"
	}
	return string(encoded) + "\n"
}
