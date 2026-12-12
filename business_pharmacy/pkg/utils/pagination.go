package utils

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// PaginationParams holds sanitized pagination, sorting, and search query parameters.
type PaginationParams struct {
	Page   int    `json:"page" form:"page"`
	Limit  int    `json:"limit" form:"limit"`
	SortBy string `json:"sort_by" form:"sort_by"`
	Order  string `json:"order" form:"order"` // "ASC" or "DESC"
	Search string `json:"search,omitempty" form:"search"`
}

// Offset calculates the SQL OFFSET value.
func (p PaginationParams) Offset() int {
	return (p.Page - 1) * p.Limit
}

// OrderClause returns a safe SQL ORDER BY clause (e.g. "created_at DESC").
// If allowedColumns are specified, it validates SortBy against them to prevent SQL injection.
func (p PaginationParams) OrderClause(allowedColumns ...string) string {
	sortBy := "created_at"
	order := "DESC"

	if p.SortBy != "" {
		isAllowed := true
		if len(allowedColumns) > 0 {
			isAllowed = false
			for _, col := range allowedColumns {
				if strings.EqualFold(p.SortBy, col) {
					isAllowed = true
					sortBy = col
					break
				}
			}
		} else {
			// Basic sanitization: only allow alphanumeric and underscores
			cleanCol := strings.TrimSpace(p.SortBy)
			valid := true
			for _, ch := range cleanCol {
				if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
					valid = false
					break
				}
			}
			if valid && cleanCol != "" {
				sortBy = cleanCol
			}
		}
		if !isAllowed {
			sortBy = "created_at"
		}
	}

	if strings.EqualFold(p.Order, "ASC") {
		order = "ASC"
	}

	return sortBy + " " + order
}

// GormScope returns a GORM scope function that applies pagination (Limit, Offset) and sorting.
func (p PaginationParams) GormScope(allowedSortColumns ...string) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset(p.Offset()).Limit(p.Limit).Order(p.OrderClause(allowedSortColumns...))
	}
}

// PaginationMeta provides information about total pages, total count, and navigation flags.
type PaginationMeta struct {
	CurrentPage int   `json:"current_page"`
	PerPage     int   `json:"per_page"`
	TotalItems  int64 `json:"total_items"`
	TotalPages  int   `json:"total_pages"`
	HasNextPage bool  `json:"has_next_page"`
	HasPrevPage bool  `json:"has_prev_page"`
}

// PaginatedResponse is a generic container for any paginated list API response.
type PaginatedResponse[T any] struct {
	Data []T            `json:"data"`
	Meta PaginationMeta `json:"meta"`
}

// ParsePagination extracts and sanitizes pagination parameters from the Gin context query params.
// Handles ?page=1&limit=20&sort_by=created_at&order=desc&search=...
func ParsePagination(c *gin.Context) PaginationParams {
	page, err := strconv.Atoi(c.DefaultQuery("page", strconv.Itoa(DefaultPage)))
	if err != nil || page < 1 {
		page = DefaultPage
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", c.DefaultQuery("per_page", strconv.Itoa(DefaultPageSize))))
	if err != nil || limit < 1 {
		limit = DefaultPageSize
	} else if limit > MaxPageSize {
		limit = MaxPageSize
	}

	sortBy := strings.TrimSpace(c.DefaultQuery("sort_by", "created_at"))
	order := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("order", "DESC")))
	if order != "ASC" && order != "DESC" {
		order = "DESC"
	}

	search := strings.TrimSpace(c.Query("search"))

	return PaginationParams{
		Page:   page,
		Limit:  limit,
		SortBy: sortBy,
		Order:  order,
		Search: search,
	}
}

// NewPaginationMeta computes metadata from total count and pagination parameters.
func NewPaginationMeta(page, limit int, totalItems int64) PaginationMeta {
	if limit <= 0 {
		limit = DefaultPageSize
	}
	totalPages := 0
	if totalItems > 0 {
		totalPages = int(math.Ceil(float64(totalItems) / float64(limit)))
	}

	return PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  totalItems,
		TotalPages:  totalPages,
		HasNextPage: page < totalPages,
		HasPrevPage: page > 1 && page <= totalPages+1,
	}
}

// NewPaginatedResponse wraps items and calculated metadata in a generic response structure.
func NewPaginatedResponse[T any](items []T, page, limit int, totalItems int64) PaginatedResponse[T] {
	if items == nil {
		items = make([]T, 0)
	}
	return PaginatedResponse[T]{
		Data: items,
		Meta: NewPaginationMeta(page, limit, totalItems),
	}
}

// ExecutePagination runs Count and Find queries on a GORM DB session and returns a typed PaginatedResponse.
// Example:
//
//	resp, err := utils.ExecutePagination[products.Product](c, db.Where("is_active = ?", true), "name", "price", "created_at")
func ExecutePagination[T any](c *gin.Context, db *gorm.DB, allowedSortFields ...string) (*PaginatedResponse[T], error) {
	params := ParsePagination(c)

	var total int64
	var model T

	// Run count on the filtered query
	if err := db.Model(&model).Count(&total).Error; err != nil {
		return nil, err
	}

	var items []T
	// Fetch paginated slice with scope
	if err := db.Scopes(params.GormScope(allowedSortFields...)).Find(&items).Error; err != nil {
		return nil, err
	}

	resp := NewPaginatedResponse(items, params.Page, params.Limit, total)
	return &resp, nil
}

// RespondPaginated is a convenience helper that executes pagination and responds with c.JSON(200, response) or handles error.
// Example:
//
//	func ListProducts(c *gin.Context) {
//	    query := database.DB.Where("is_active = ?", true)
//	    utils.RespondPaginated[products.Product](c, query, "name", "base_price", "created_at")
//	}
func RespondPaginated[T any](c *gin.Context, db *gorm.DB, allowedSortFields ...string) {
	resp, err := ExecutePagination[T](c, db, allowedSortFields...)
	if err != nil {
		InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// ParseCommaSeparatedIDs parses a comma-delimited string of numbers (e.g. "1,2,3") into a slice of uints.
func ParseCommaSeparatedIDs(s string) []uint {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	var ids []uint
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if val, err := strconv.ParseUint(p, 10, 64); err == nil && val > 0 {
			ids = append(ids, uint(val))
		}
	}
	return ids
}

// ParseCommaSeparatedValues splits a comma-delimited string into trimmed non-empty tokens.
func ParseCommaSeparatedValues(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
