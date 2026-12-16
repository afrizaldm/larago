package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func paginationFor(t *testing.T, query string) Pagination {
	t.Helper()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/api/cars"+query, nil)

	return ParsePagination(c)
}

func TestParsePagination(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want Pagination
	}{
		{"defaults", "", Pagination{Page: 1, PerPage: DefaultPerPage}},
		{"explicit", "?page=2&per_page=20", Pagination{Page: 2, PerPage: 20}},
		{"zero page", "?page=0", Pagination{Page: 1, PerPage: DefaultPerPage}},
		{"negative page", "?page=-5", Pagination{Page: 1, PerPage: DefaultPerPage}},
		{"non numeric page", "?page=abc", Pagination{Page: 1, PerPage: DefaultPerPage}},
		{"zero per page", "?per_page=0", Pagination{Page: 1, PerPage: DefaultPerPage}},
		{"per page over cap", "?per_page=1000", Pagination{Page: 1, PerPage: MaxPerPage}},
		{"page over cap", "?page=1000001", Pagination{Page: MaxPage, PerPage: DefaultPerPage}},
		{"page at int limit", "?page=9223372036854775807", Pagination{Page: MaxPage, PerPage: DefaultPerPage}},
		{"page over int range", "?page=99999999999999999999999", Pagination{Page: 1, PerPage: DefaultPerPage}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := paginationFor(t, tc.url); got != tc.want {
				t.Fatalf("ParsePagination(%q) = %#v, want %#v", tc.url, got, tc.want)
			}
		})
	}
}

func TestPaginationOffset(t *testing.T) {
	cases := []struct {
		pagination Pagination
		want       int
	}{
		{Pagination{Page: 1, PerPage: 15}, 0},
		{Pagination{Page: 2, PerPage: 15}, 15},
		{Pagination{Page: 3, PerPage: 10}, 20},
		{Pagination{Page: MaxPage, PerPage: MaxPerPage}, (MaxPage - 1) * MaxPerPage},
	}

	for _, tc := range cases {
		if got := tc.pagination.Offset(); got != tc.want {
			t.Errorf("Offset(%#v) = %d, want %d", tc.pagination, got, tc.want)
		}
	}
	if maxOffset := (Pagination{Page: MaxPage, PerPage: MaxPerPage}).Offset(); maxOffset <= 0 {
		t.Fatalf("max offset overflowed to %d", maxOffset)
	}
}

func TestSessionLogoutOptionsKeepCookieAttributes(t *testing.T) {
	production := SessionLogoutOptions(true)
	if production.Path != "/" || production.MaxAge != -1 || !production.HttpOnly {
		t.Fatalf("logout options = %#v", production)
	}
	if !production.Secure || production.SameSite != http.SameSiteLaxMode {
		t.Fatalf("production logout must keep Secure and SameSite=Lax, got %#v", production)
	}

	local := SessionLogoutOptions(false)
	if local.Secure {
		t.Fatal("local logout must not force Secure")
	}
	if local.SameSite != http.SameSiteLaxMode || !local.HttpOnly {
		t.Fatalf("local logout lost attributes: %#v", local)
	}
}
