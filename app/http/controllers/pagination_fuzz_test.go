package controllers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

// FuzzParsePagination checks the bounds promised by ParsePagination for any
// page/per_page query pair: values stay in range and the offset never goes
// negative or overflows.
func FuzzParsePagination(f *testing.F) {
	f.Add("2", "20")
	f.Add("0", "1000")
	f.Add("-5", "abc")
	f.Add("99999999999999999999999", "-1")

	gin.SetMode(gin.TestMode)
	f.Fuzz(func(t *testing.T, page, perPage string) {
		query := url.Values{}
		query.Set("page", page)
		query.Set("per_page", perPage)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/api/cars?"+query.Encode(), nil)

		got := ParsePagination(c)
		if got.Page < 1 || got.Page > MaxPage {
			t.Fatalf("page = %d, want within [1, %d]", got.Page, MaxPage)
		}
		if got.PerPage < 1 || got.PerPage > MaxPerPage {
			t.Fatalf("per_page = %d, want within [1, %d]", got.PerPage, MaxPerPage)
		}
		maxOffset := (MaxPage - 1) * MaxPerPage
		if off := got.Offset(); off < 0 || off > maxOffset {
			t.Fatalf("offset = %d, want within [0, %d]", off, maxOffset)
		}
	})
}
