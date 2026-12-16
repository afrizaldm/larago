package controllers

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	// DefaultPerPage mirrors Laravel's paginate() default.
	DefaultPerPage = 15
	// MaxPerPage is the largest page a client may ask for.
	MaxPerPage = 100
	// MaxPage keeps the offset far below the int limit, so a huge ?page= cannot
	// overflow it (SQLite would return the first rows, MySQL an error).
	MaxPage = 1_000_000
)

// Pagination is a parsed page/per_page pair.
type Pagination struct {
	Page    int
	PerPage int
}

// Offset converts the page to a row offset. With MaxPage and MaxPerPage the
// largest value is 99,999,900, which fits every supported platform.
func (p Pagination) Offset() int { return (p.Page - 1) * p.PerPage }

// ParsePagination reads ?page= and ?per_page=. Invalid values fall back to the
// defaults; page is clamped to MaxPage and per_page to MaxPerPage, so one
// request cannot read the whole table.
func ParsePagination(c *gin.Context) Pagination {
	page := positive(c.Query("page"), 1)
	if page > MaxPage {
		page = MaxPage
	}
	perPage := positive(c.Query("per_page"), DefaultPerPage)
	if perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return Pagination{Page: page, PerPage: perPage}
}

func positive(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}
