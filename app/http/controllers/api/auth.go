package api

import (
	"fmt"
	"net/http"
	"strings"

	"simple-api/app/http/controllers"
	"simple-api/app/http/middlewares"
	"simple-api/app/models"
	"simple-api/boostrap/module/auth/jwt"
	"simple-api/config"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type RegisterRequest struct {
	Name  string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required,email"`
	// max=72 matches bcrypt's input limit: longer passwords are silently
	// truncated, so two different passwords could unlock the same account.
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,max=72"`
}

// maxPasswordBytes is bcrypt's input limit. The validator's max=72 counts
// runes, so a multibyte password may pass 72 runes and still exceed 72 bytes;
// bcrypt refuses it, which would surface as a 500 instead of a 422.
const maxPasswordBytes = 72

func passwordTooLong(c *gin.Context, password string) bool {
	if len(password) <= maxPasswordBytes {
		return false
	}
	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"message": "The given data was invalid.",
		"errors": map[string][]string{
			"password": {fmt.Sprintf("The password field must not be greater than %d bytes.", maxPasswordBytes)},
		},
	})
	return true
}

func Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		controllers.ValidationFailed(c, err)
		return
	}
	if passwordTooLong(c, req.Password) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))

	var existing models.User
	if err := models.DB.Where("email = ?", email).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"message": "Email already registered"})
		return
	}

	user := models.User{Name: strings.TrimSpace(req.Name), Email: email}
	if err := user.SetPassword(req.Password); err != nil {
		controllers.ServerError(c)
		return
	}

	if err := models.DB.Create(&user).Error; err != nil {
		// Two registrations for the same email can race past the check above;
		// the unique index then rejects one of them. Report that as 409, not 500.
		var clash models.User
		if findErr := models.DB.Where("email = ?", email).First(&clash).Error; findErr == nil {
			c.JSON(http.StatusConflict, gin.H{"message": "Email already registered"})
			return
		}
		controllers.ServerError(c)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		controllers.ValidationFailed(c, err)
		return
	}
	if passwordTooLong(c, req.Password) {
		return
	}

	var user models.User
	if err := models.DB.Where("email = ?", strings.ToLower(strings.TrimSpace(req.Email))).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	if !user.CheckPassword(req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	// The password is right: forget this client's failed attempts so repeated
	// valid logins in one minute do not run into the limiter.
	middlewares.ResetLoginAttempts(c)

	appConfig := config.AppInstance()
	token, err := jwt.Instance().Generate(user.ID, user.Email, appConfig.APP_SECRET_KEY, appConfig.APP_JWT_TTL_MINUTES)
	if err != nil {
		controllers.ServerError(c)
		return
	}

	// API routes authenticate with the JWT only. Writing a session cookie here
	// made a browser that logged in through the API look signed in to /auth.
	c.JSON(http.StatusOK, gin.H{
		"user":  user,
		"token": token,
	})
}

func Logout(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	// Clear empties the payload but keeps the cookie for another 24 hours;
	// MaxAge -1 tells the browser to drop it now.
	session.Options(controllers.SessionLogoutOptions(config.AppInstance().APP_ENV == "production"))
	if err := session.Save(); err != nil {
		controllers.ServerError(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Logged out"})
}

func Me(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
