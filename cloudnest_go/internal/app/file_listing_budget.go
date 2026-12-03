package app

import (
	"context"
	"net/http"

	"cloudenest_go/internal/filepage"
	"github.com/gin-gonic/gin"
)

// Bound metadata enumeration before authentication can wait for an SQL slot.
// File bytes, ZIPs, previews and all other long-lived requests retain their
// existing independent deadlines; only the three exact enumeration routes use this.
func fileListingBudget(c *gin.Context) {
	if c.Request.Method == http.MethodGet && (c.FullPath() == "/api/files" || c.FullPath() == "/api/files/recycle-bin" || c.FullPath() == "/api/files/search") {
		ctx, cancel := context.WithTimeout(c.Request.Context(), filepage.Timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
	}
	c.Next()
}
