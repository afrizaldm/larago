package routes

import (
	"simple-api/app/http/controllers/web"
	"simple-api/app/http/middlewares"
)

type Web struct {
	Router
}

func NewWeb() *Web {
	return &Web{}
}

func (w *Web) Setup(r *Engine) {
	r.GET("/", web.Dashboard)
	r.GET("/ping", web.Ping)
	r.GET("/health", web.Health)
	r.GET("/health/ready", web.Ready)
	r.GET("/version", web.VersionInfo)

	auth := r.Group("/auth", middlewares.LoginRateLimit())
	{
		auth.POST("/login", web.Login)

		protected := auth.Group("", middlewares.Auth("session"))
		protected.POST("/logout", web.Logout)
		protected.GET("/check", web.AuthCheck)
		protected.GET("/ping", web.AuthPing)
	}
}
