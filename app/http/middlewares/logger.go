package middlewares

import (
	"time"

	"simple-api/boostrap/module/logger"

	"github.com/gin-gonic/gin"
)

// Logger writes one request log line to the active channel (stdout JSON, legacy
// text file, or none). The channel is opened once at boot, not per request.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		_ = logger.LogRequest(logger.Entry{
			Level:     "info",
			Time:      time.Now(),
			Method:    c.Request.Method,
			Path:      c.Request.URL.Path,
			Status:    c.Writer.Status(),
			Latency:   time.Since(start),
			RequestID: GetRequestID(c),
		})
	}
}
