package server

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"simple-api/app/models"
	"simple-api/routes"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

// Server timeouts are constants, not env: one instance behind a
// reverse proxy does not need per-deploy variation.
const (
	ReadTimeout       = 15 * time.Second
	WriteTimeout      = 30 * time.Second
	ReadHeaderTimeout = 5 * time.Second
	IdleTimeout       = 60 * time.Second
	MaxHeaderBytes    = 1 << 20 // 1 MiB
)

type IServer interface {
	SetupRoutes(routes ...routes.Router) *Server
	Static(relativePath string, root string) *Server
	Run(port string)
}

type Server struct {
	*routes.Engine
}

// NewServer creates an engine without global middleware. SecurityHeaders, RequestID,
// Logger, and Recovery are installed by app.Boot so their order lives in one place.
func NewServer() *Server {
	engine := gin.New()

	return &Server{
		&routes.Engine{Engine: engine},
	}
}

func (server *Server) SetupRoutes(list ...routes.Router) *Server {
	for _, route := range list {
		route.Setup(server.Engine)
	}
	return server
}

// Static mounts the public folder when it exists. Views are not mounted in v1.
func (server *Server) Static(relativePath string, root string) *Server {
	if _, err := os.Stat(root); err != nil {
		return server
	}
	server.Engine.Static(relativePath, root)
	return server
}

// LoadHTMLGlob is kept for later but is not called at boot.
func (server *Server) LoadHTMLGlob(pattern ...string) *Server {
	p := "resources/views/*.html"
	if len(pattern) > 0 {
		p = pattern[0]
	}
	server.Engine.LoadHTMLGlob(p)
	return server
}

// closeDB closes the SQL pool on shutdown so no connection is left hanging.
func closeDB() {
	if models.DB == nil || models.DB.DB == nil {
		return
	}
	if sqlDB, err := models.DB.DB.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// Run uses http.Server + SIGINT/SIGTERM signals, with a 10 second shutdown timeout.
// Ctrl+C still stops the process as usual.
func (server *Server) Run(port ...string) {
	p := ":8080"
	if len(port) > 0 && port[0] != "" {
		p = port[0]
	}

	if gin.Mode() == gin.DebugMode {
		log.Println("Larago listening on", p)
	}

	httpServer := &http.Server{
		Addr:              p,
		Handler:           server.Engine,
		ReadTimeout:       ReadTimeout,
		WriteTimeout:      WriteTimeout,
		ReadHeaderTimeout: ReadHeaderTimeout,
		IdleTimeout:       IdleTimeout,
		MaxHeaderBytes:    MaxHeaderBytes,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-quit
	log.Println("shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}

	closeDB()
}
