package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Version is set at build time via ldflags (-X main.version / -X main.buildTime).
// Without it the value is "dev" so the endpoint still answers.
var (
	Version   = "dev"
	BuildTime = "dev"
)

// VersionInfo returns the version and build time without auth.
func VersionInfo(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"version":    Version,
		"build_time": BuildTime,
	})
}
