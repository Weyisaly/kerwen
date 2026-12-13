package delivery

import (
	"time"

	"gorm.io/gorm"
)

// DeliveryTrackingPoint stores a courier's timestamped location for a call.
type DeliveryTrackingPoint struct {
	gorm.Model
	DeliveryCallID uint      `json:"delivery_call_id" gorm:"index;not null"`
	DriverID       uint      `json:"driver_id" gorm:"index;not null"`
	Latitude       float64   `json:"latitude" gorm:"type:decimal(10,8);not null"`
	Longitude      float64   `json:"longitude" gorm:"type:decimal(11,8);not null"`
	Speed          float64   `json:"speed" gorm:"type:decimal(8,2);default:0"`
	Heading        float64   `json:"heading" gorm:"type:decimal(7,2);default:0"`
	Accuracy       float64   `json:"accuracy" gorm:"type:decimal(8,2);default:0"`
	RecordedAt     time.Time `json:"recorded_at" gorm:"index;not null"`
}

func (DeliveryTrackingPoint) TableName() string { return "delivery_tracking_points" }
