package routes

import (
	apiController "simple-api/app/http/controllers/api"
	"simple-api/app/http/middlewares"
)

type Api struct {
	Router
}

func NewApi() *Api {
	return &Api{}
}

func (a *Api) Setup(r *Engine) {
	api := r.Group("/api")
	{
		api.GET("/", apiController.Ping)
		api.GET("/ping", apiController.Ping)

		limited := api.Group("", middlewares.LoginRateLimit())
		limited.POST("/auth/register", apiController.Register)
		limited.POST("/auth/login", apiController.Login)

		// Old aliases, kept until old clients migrate.
		limited.POST("/register", apiController.Register)
		limited.POST("/login", apiController.Login)

		protected := api.Group("", middlewares.Auth("jwt"))
		protected.GET("/auth/me", apiController.Me)
		protected.POST("/auth/logout", apiController.Logout)

		protected.APIResource("/cars", &apiController.CarController{})

		users := &apiController.UserController{}
		protected.GET("/users", users.Index)
		protected.GET("/users/:user", users.Show)
	}
}
