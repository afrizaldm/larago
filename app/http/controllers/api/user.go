package api

import (
	"net/http"
	"strconv"

	"simple-api/app/http/controllers"
	"simple-api/app/http/middlewares"
	"simple-api/app/models"

	"github.com/gin-gonic/gin"
)

type UserController struct {
	controllers.ControllerResources
}

// Index returns only the authenticated user: v1 has no admin role, so listing
// every account would leak other people's email addresses (IDOR).
func (ctr *UserController) Index(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"users": []models.User{*user}, "count": 1})
}

// Show answers only for the authenticated user. The id is parsed as a number,
// never passed to GORM as a raw string (that allowed SQL injection), and other
// ids get 404 so the endpoint cannot be used to enumerate accounts.
func (ctr *UserController) Show(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	id, err := strconv.ParseUint(c.Param("user"), 10, 64)
	if err != nil || uint(id) != user.ID {
		controllers.NotFound(c, "User not found")
		return
	}

	var found models.User
	if err := models.DB.First(&found, uint(id)).Error; err != nil {
		controllers.NotFound(c, "User not found")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": found})
}
