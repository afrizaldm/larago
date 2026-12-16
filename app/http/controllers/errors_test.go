package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func testContext(t *testing.T, body string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/cars", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, recorder
}

type errorResponse struct {
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors"`
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) errorResponse {
	t.Helper()

	var payload errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("body is not JSON: %q", recorder.Body.String())
	}
	return payload
}

func TestValidationFailedReportsInvalidFields(t *testing.T) {
	var req struct {
		Name  string `json:"name" binding:"required"`
		Email string `json:"email" binding:"required,email"`
	}

	c, recorder := testContext(t, `{"email":"nope"}`)
	if err := c.ShouldBindJSON(&req); err == nil {
		t.Fatal("expected binding to fail")
	} else {
		ValidationFailed(c, err)
	}

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
	payload := decodeError(t, recorder)
	if payload.Message != "The given data was invalid." {
		t.Fatalf("message = %q", payload.Message)
	}
	if len(payload.Errors["name"]) == 0 || len(payload.Errors["email"]) == 0 {
		t.Fatalf("errors = %#v, want both name and email", payload.Errors)
	}
}

func TestValidationFailedAnswers413ForOversizeBody(t *testing.T) {
	c, recorder := testContext(t, ``)
	ValidationFailed(c, fmt.Errorf("read body: %w", &http.MaxBytesError{Limit: 1}))

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", recorder.Code)
	}
	if payload := decodeError(t, recorder); payload.Message != "Request body too large" {
		t.Fatalf("message = %q", payload.Message)
	}
}

func TestValidationFailedUsesBodyErrorForUnknownDecodeFailure(t *testing.T) {
	c, recorder := testContext(t, `{`)
	if err := c.ShouldBindJSON(&struct{}{}); err == nil {
		t.Fatal("expected a decode error")
	} else {
		ValidationFailed(c, err)
	}

	payload := decodeError(t, recorder)
	if len(payload.Errors["body"]) == 0 {
		t.Fatalf("errors = %#v, want a body error", payload.Errors)
	}
}

func TestNotFoundAndServerErrorDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("not found default", func(t *testing.T) {
		c, recorder := testContext(t, ``)
		NotFound(c)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", recorder.Code)
		}
		if payload := decodeError(t, recorder); payload.Message != "Not found" {
			t.Fatalf("message = %q", payload.Message)
		}
	})

	t.Run("custom messages", func(t *testing.T) {
		c, recorder := testContext(t, ``)
		NotFound(c, "Car not found")
		if payload := decodeError(t, recorder); payload.Message != "Car not found" {
			t.Fatalf("message = %q", payload.Message)
		}

		c, recorder = testContext(t, ``)
		ServerError(c)
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", recorder.Code)
		}
		if payload := decodeError(t, recorder); payload.Message != "Server error" {
			t.Fatalf("message = %q", payload.Message)
		}
	})
}
