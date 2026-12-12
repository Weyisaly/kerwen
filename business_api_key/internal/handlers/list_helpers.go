package handlers

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func applySearchILIKE(q *gorm.DB, search string, cols ...string) *gorm.DB {
	s := strings.TrimSpace(search)
	if s == "" || len(cols) == 0 {
		return q
	}
	like := "%" + s + "%"
	clauses := make([]string, len(cols))
	args := make([]any, len(cols))
	for i, col := range cols {
		clauses[i] = col + " ILIKE ?"
		args[i] = like
	}
	return q.Where("("+strings.Join(clauses, " OR ")+")", args...)
}

func applyBoolParam(c *gin.Context, q *gorm.DB, param, col string) *gorm.DB {
	if raw := strings.TrimSpace(c.Query(param)); raw != "" {
		return q.Where(col+" = ?", raw == "true" || raw == "1")
	}
	return q
}

func applyUintParam(c *gin.Context, q *gorm.DB, param, col string) *gorm.DB {
	if raw := strings.TrimSpace(c.Query(param)); raw != "" {
		if id, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return q.Where(col+" = ?", id)
		}
	}
	return q
}

func applyStrParam(c *gin.Context, q *gorm.DB, param, col string) *gorm.DB {
	if raw := strings.TrimSpace(c.Query(param)); raw != "" {
		return q.Where(col+" = ?", raw)
	}
	return q
}

func applyUpperInParam(c *gin.Context, q *gorm.DB, param, col string) *gorm.DB {
	if raw := strings.TrimSpace(c.Query(param)); raw != "" {
		parts := strings.Split(raw, ",")
		vals := make([]string, 0, len(parts))
		for _, p := range parts {
			if v := strings.ToUpper(strings.TrimSpace(p)); v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) > 0 {
			return q.Where("UPPER("+col+") IN ?", vals)
		}
	}
	return q
}

func applyFloatRangeParams(c *gin.Context, q *gorm.DB, minParam, maxParam, col string) *gorm.DB {
	if raw := strings.TrimSpace(c.Query(minParam)); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			q = q.Where(col+" >= ?", v)
		}
	}
	if raw := strings.TrimSpace(c.Query(maxParam)); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			q = q.Where(col+" <= ?", v)
		}
	}
	return q
}

func applyCreatedRangeParams(c *gin.Context, q *gorm.DB, col string) *gorm.DB {
	if fromStr := strings.TrimSpace(c.Query("created_from")); fromStr != "" {
		if t, err := parseFlexibleTime(fromStr, false); err == nil {
			q = q.Where(col+" >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("created_to")); toStr != "" {
		if t, err := parseFlexibleTime(toStr, true); err == nil {
			q = q.Where(col+" <= ?", t)
		}
	}
	return q
}

func parseFlexibleTime(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}
	return t, nil
}
