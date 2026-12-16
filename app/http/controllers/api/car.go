package api

import (
	"net/http"
	"strconv"

	"simple-api/app/http/controllers"
	"simple-api/app/http/middlewares"
	"simple-api/app/models"

	"github.com/gin-gonic/gin"
)

type carRequest struct {
	Name  string `json:"name" binding:"required"`
	Plate string `json:"plate" binding:"required"`
}

type CarController struct {
	controllers.ControllerResources
}

// Index lists only the caller's cars, paginated so the table cannot be dumped
// in one response.
func (ctr *CarController) Index(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	page := controllers.ParsePagination(c)
	base := models.DB.Model(&models.Car{}).Where("user_id = ?", user.ID)

	var total int64
	if err := base.Count(&total).Error; err != nil {
		controllers.ServerError(c)
		return
	}

	var cars []models.Car
	if err := base.Order("id").Limit(page.PerPage).Offset(page.Offset()).Find(&cars).Error; err != nil {
		controllers.ServerError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"cars":     cars,
		"count":    total,
		"page":     page.Page,
		"per_page": page.PerPage,
	})
}

func (ctr *CarController) Store(c *gin.Context) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	var req carRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		controllers.ValidationFailed(c, err)
		return
	}

	car := models.Car{Name: req.Name, Plate: req.Plate, UserID: user.ID}
	if err := models.DB.Create(&car).Error; err != nil {
		controllers.ServerError(c)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"car": car})
}

func (ctr *CarController) Show(c *gin.Context) {
	car, ok := findCar(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"car": car})
}

func (ctr *CarController) Update(c *gin.Context) {
	car, ok := findCar(c)
	if !ok {
		return
	}

	var req carRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		controllers.ValidationFailed(c, err)
		return
	}

	car.Name = req.Name
	car.Plate = req.Plate
	if err := models.DB.Save(car).Error; err != nil {
		controllers.ServerError(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"car": car})
}

func (ctr *CarController) Destroy(c *gin.Context) {
	car, ok := findCar(c)
	if !ok {
		return
	}

	if err := models.DB.Delete(car).Error; err != nil {
		controllers.ServerError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Car deleted"})
}

// findCar parses the id as a number and scopes the lookup to the caller's own
// cars, so another user's car is answered with 404, not shown or edited.
func findCar(c *gin.Context) (*models.Car, bool) {
	user := middlewares.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return nil, false
	}

	id, err := strconv.ParseUint(c.Param("car"), 10, 64)
	if err != nil {
		controllers.NotFound(c, "Car not found")
		return nil, false
	}

	var car models.Car
	if err := models.DB.Where("id = ? AND user_id = ?", uint(id), user.ID).First(&car).Error; err != nil {
		controllers.NotFound(c, "Car not found")
		return nil, false
	}

	return &car, true
}
