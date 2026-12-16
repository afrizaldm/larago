package app

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"simple-api/app/http/middlewares"
	"simple-api/app/models"
	"simple-api/boostrap/module/auth/session"
	"simple-api/boostrap/module/logger"
	"simple-api/config"
	"simple-api/routes"
	"simple-api/server"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// Boot prepares config, database, session, and routes without running the server.
// Used by `goat route:list` and tests. A boot failure is an error, not a panic.
func Boot() (*server.Server, error) {
	appConfig := config.AppInstance()
	dbConfig := config.DatabaseInstance()

	if err := config.ValidateProduction(appConfig, dbConfig); err != nil {
		return nil, err
	}
	if err := config.ValidateJWT(appConfig); err != nil {
		return nil, err
	}

	if err := logger.Open(appConfig.LOG_CHANNEL); err != nil {
		return nil, err
	}

	if appConfig.APP_ENV == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	if _, err := models.Setup(); err != nil {
		return nil, err
	}

	srv := server.NewServer()

	// Global order: SecurityHeaders -> RequestID -> Logger -> Recovery ->
	// ValidatePostSize -> sessions -> routes. Logger and Recovery apply to every
	// route, including web, static, and 404.
	if appConfig.APP_ENV == "production" {
		srv.Engine.Use(middlewares.SecurityHeadersProduction())
	} else {
		srv.Engine.Use(middlewares.SecurityHeaders())
	}
	srv.Engine.Use(middlewares.RequestID())
	srv.Engine.Use(middlewares.Logger())
	srv.Engine.Use(middlewares.Recovery())
	srv.Engine.Use(middlewares.ValidatePostSize())

	store := session.Create(appConfig.APP_SECRET_KEY)
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   86400,
		HttpOnly: true,
		Secure:   appConfig.APP_ENV == "production",
		SameSite: http.SameSiteLaxMode,
	})
	srv.Engine.Use(sessions.Sessions("larago-session", store))

	proxies := appConfig.APP_TRUSTED_PROXIES
	if len(proxies) == 0 {
		proxies = nil
	}
	if err := srv.SetTrustedProxies(proxies); err != nil {
		return nil, fmt.Errorf("invalid APP_TRUSTED_PROXIES: %w", err)
	}
	// The login limiter uses X-Forwarded-For only from the same trusted proxy.
	// An empty list means no proxy is trusted.
	middlewares.DefaultLoginLimiter.SetTrustedProxies(proxies)

	srv.SetupRoutes(
		routes.NewWeb(),
		routes.NewApi(),
	)

	srv.Static("/"+appConfig.APP_PUBLIC, "./"+appConfig.APP_PUBLIC)

	srv.Engine.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not found"})
	})
	srv.Engine.MethodNotAllowed()

	return srv, nil
}

// mustBoot is used by the CLI and main: a boot failure prints one line to stderr and exits 1.
func mustBoot() *server.Server {
	srv, err := Boot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "larago: boot failed:", err)
		os.Exit(1)
	}
	return srv
}

func Run() {
	appConfig := config.AppInstance()

	srv := mustBoot()
	log.Printf("Larago %s listening on %s", appConfig.APP_ENV, appConfig.APP_PORT)
	srv.Run(appConfig.APP_PORT)
}
