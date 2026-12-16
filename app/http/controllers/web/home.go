package web

import (
	"net/http"
	"strings"

	"simple-api/app/http/controllers"
	"simple-api/app/http/middlewares"
	"simple-api/app/models"
	"simple-api/config"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// Dashboard returns JSON because views are postponed from v1.
func Dashboard(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Larago is running",
		"docs":    "/api/ping",
	})
}

func Ping(c *gin.Context) {
	c.String(http.StatusOK, "pong")
}

func Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" form:"email" query:"email" binding:"required"`
		Password string `json:"password" form:"password" query:"password" binding:"required"`
	}
	if err := c.ShouldBind(&req); err != nil {
		controllers.ValidationFailed(c, err)
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if err := validator.New().Var(email, "email"); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"message": "The given data was invalid.",
			"errors": map[string][]string{
				"email": {"The email field must be a valid email address."},
			},
		})
		return
	}

	var user models.User
	if err := models.DB.Where("email = ?", email).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	if !user.CheckPassword(req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	// Valid credentials clear the failed-attempt counter for this client.
	middlewares.ResetLoginAttempts(c)

	session := sessions.Default(c)
	session.Set("user_id", user.ID)
	if err := session.Save(); err != nil {
		controllers.ServerError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Login successful", "user": user})
}

func Logout(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	// Expire the cookie too, otherwise it stays in the browser until its max age.
	session.Options(controllers.SessionLogoutOptions(config.AppInstance().APP_ENV == "production"))
	if err := session.Save(); err != nil {
		controllers.ServerError(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Logout successful"})
}

func AuthCheck(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Welcome " + user.Name, "user": user})
}

func AuthPing(c *gin.Context) {
	c.String(http.StatusOK, "pong")
}
