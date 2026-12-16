package middlewares

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"simple-api/boostrap/module/logger"

	"github.com/gin-gonic/gin"
)

// Recovery replaces gin.Recovery. A panic is answered with 500 JSON without
// internal details, and always logged as one JSON line to stderr (level=error,
// request_id, error, stack) even when LOG_CHANNEL=none. If the response was
// already sent, the status is not overwritten; only Abort is called.
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}

			_ = logger.WriteError(GetRequestID(c), fmt.Sprint(recovered), debug.Stack())

			if c.Writer.Written() {
				c.Abort()
				return
			}

			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"message": "Server error"})
		}()

		c.Next()
	}
}
