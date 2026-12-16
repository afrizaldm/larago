package middlewares

import (
	"fmt"
	"net/http"
	"strings"

	"simple-api/app/models"
	"simple-api/boostrap/module/auth/jwt"
	"simple-api/config"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

const AuthUserKey = "auth.user"

// Auth protects routes with the "jwt" guard (API) or "session" guard (web).
// Without an argument, the guard is chosen from the Authorization header.
func Auth(guard ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		selected := "auto"
		if len(guard) > 0 {
			selected = guard[0]
		}

		var user *models.User
		var err error

		switch selected {
		case "jwt":
			user, err = userFromJWT(c)
		case "session":
			user, err = userFromSession(c)
		default:
			if c.GetHeader("Authorization") != "" {
				user, err = userFromJWT(c)
			} else {
				user, err = userFromSession(c)
			}
		}

		if err != nil || user == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
			c.Abort()
			return
		}

		c.Set(AuthUserKey, user)
		c.Next()
	}
}

// CurrentUser returns the user installed by the Auth middleware.
func CurrentUser(c *gin.Context) *models.User {
	value, ok := c.Get(AuthUserKey)
	if !ok {
		return nil
	}
	user, ok := value.(*models.User)
	if !ok {
		return nil
	}
	return user
}

func userFromJWT(c *gin.Context) (*models.User, error) {
	authHeader := c.GetHeader("Authorization")
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, fmt.Errorf("malformed authorization header")
	}

	claims, err := jwt.Instance().Validate(config.AppInstance().APP_SECRET_KEY, parts[1])
	if err != nil {
		return nil, err
	}

	var user models.User
	if err := models.DB.First(&user, claims.UserID).Error; err != nil {
		return nil, err
	}

	return &user, nil
}

func userFromSession(c *gin.Context) (*models.User, error) {
	session := sessions.Default(c)
	value := session.Get("user_id")
	if value == nil {
		return nil, fmt.Errorf("no session")
	}

	var id uint
	switch v := value.(type) {
	case uint:
		id = v
	case int:
		id = uint(v)
	case int64:
		id = uint(v)
	case float64:
		id = uint(v)
	default:
		return nil, fmt.Errorf("invalid session value")
	}

	var user models.User
	if err := models.DB.First(&user, id).Error; err != nil {
		return nil, err
	}

	return &user, nil
}
