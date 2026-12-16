package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// ValidationFailed sends the same 422 envelope for every endpoint.
// A body over the http.MaxBytesReader limit is answered with 413, not 422.
func ValidationFailed(c *gin.Context, err error) {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "Request body too large"})
		return
	}

	fields := map[string][]string{}

	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		for _, fieldError := range validationErrors {
			field := strings.ToLower(fieldError.Field())
			fields[field] = append(fields[field], validationMessage(field, fieldError))
		}
	} else {
		fields["body"] = []string{"The request body is invalid."}
	}

	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"message": "The given data was invalid.",
		"errors":  fields,
	})
}

func NotFound(c *gin.Context, message ...string) {
	text := "Not found"
	if len(message) > 0 && message[0] != "" {
		text = message[0]
	}
	c.JSON(http.StatusNotFound, gin.H{"message": text})
}

func ServerError(c *gin.Context, message ...string) {
	text := "Server error"
	if len(message) > 0 && message[0] != "" {
		text = message[0]
	}
	c.JSON(http.StatusInternalServerError, gin.H{"message": text})
}

func validationMessage(field string, fieldError validator.FieldError) string {
	switch fieldError.Tag() {
	case "required":
		return fmt.Sprintf("The %s field is required.", field)
	case "email":
		return fmt.Sprintf("The %s field must be a valid email address.", field)
	case "min":
		return fmt.Sprintf("The %s field must be at least %s characters.", field, fieldError.Param())
	case "max":
		return fmt.Sprintf("The %s field must not be greater than %s characters.", field, fieldError.Param())
	default:
		return fmt.Sprintf("The %s field is invalid.", field)
	}
}
