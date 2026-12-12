package system

import (
	"time"

	"gorm.io/datatypes"
)

// ActivityLog stores immutable HTTP audit records asynchronously written by ActivityLogger.
type ActivityLog struct {
	ID                uint           `json:"id" gorm:"primaryKey"`
	UserID            *uint          `json:"user_id,omitempty" gorm:"index"`
	UserRole          string         `json:"user_role" gorm:"size:32;index"`
	Method            string         `json:"method" gorm:"size:12;index"`
	Path              string         `json:"path" gorm:"size:255;index"`
	QueryParams       datatypes.JSON `json:"query_params,omitempty" gorm:"type:jsonb"`
	ClientIP          string         `json:"client_ip" gorm:"size:64"`
	UserAgent         string         `json:"user_agent" gorm:"size:500"`
	RequestHeaders    datatypes.JSON `json:"request_headers,omitempty" gorm:"type:jsonb"`
	RequestBody       datatypes.JSON `json:"request_body,omitempty" gorm:"type:jsonb"`
	RequestTruncated  bool           `json:"request_truncated" gorm:"default:false"`
	ResponseStatus    int            `json:"status_code" gorm:"index"`
	ResponseBody      datatypes.JSON `json:"response_body,omitempty" gorm:"type:jsonb"`
	ResponseTruncated bool           `json:"response_truncated" gorm:"default:false"`
	LatencyMS         int64          `json:"latency_ms"`
	CreatedAt         time.Time      `json:"created_at" gorm:"index"`
}
