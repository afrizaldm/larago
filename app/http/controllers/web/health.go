package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health is the liveness probe: it answers as long as the process can serve
// HTTP. It must not touch the database, so a dead database cannot make an
// orchestrator restart an otherwise healthy container. Readiness lives at
// /health/ready and is the one that checks dependencies.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
