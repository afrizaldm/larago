package middlewares

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// DefaultMaxBodySize is the v1 request body limit: 1 MiB.
// There are no uploads yet, so no env is needed.
const DefaultMaxBodySize int64 = 1 << 20

// MessageRequestTooLarge is the 413 body for an oversized request.
const MessageRequestTooLarge = "Request body too large"

// ValidatePostSize rejects bodies larger than maxBytes (default DefaultMaxBodySize).
// A Content-Length that already exceeds the limit is rejected at once with 413; a
// chunked body / missing Content-Length is still capped by http.MaxBytesReader, and
// its error is mapped by controllers.ValidationFailed to the same 413.
func ValidatePostSize(maxBytes ...int64) gin.HandlerFunc {
	limit := DefaultMaxBodySize
	if len(maxBytes) > 0 && maxBytes[0] > 0 {
		limit = maxBytes[0]
	}

	return func(c *gin.Context) {
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"message": MessageRequestTooLarge})
			return
		}

		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}

		c.Next()
	}
}
