package vendors

import (
	"time"
)

// Ensure time is referenced.
var _ = time.Time{}

// Delivery Agent DTOs for Business Control Panel
// ---------------------------------------------------------------

// DeliveryAgentListResponse is a compact delivery agent representation for lists.
type DeliveryAgentListResponse struct {
	ID                uint    `json:"id"`
	Code              string  `json:"code"`
	Login             string  `json:"login"`
	Name              string  `json:"name"`
	PhoneNumber       string  `json:"phone_number"`
	Email             string  `json:"email,omitempty"`
	Avatar            string  `json:"avatar,omitempty"`
	VehicleType       string  `json:"vehicle_type,omitempty"`
	VehicleNumber     string  `json:"vehicle_number,omitempty"`
	VehicleModel      string  `json:"vehicle_model,omitempty"`
	VehicleColor      string  `json:"vehicle_color,omitempty"`
	Status            string  `json:"status"` // active, offline, busy, suspended, inactive
	IsAvailable       bool    `json:"is_available"`
	Rating            float64 `json:"rating"`
	ReviewCount       int     `json:"review_count"`
	Longitude         float64 `json:"longitude"`
	Latitude          float64 `json:"latitude"`
	CityID            *uint   `json:"city_id,omitempty"`
	CityName          string  `json:"city_name,omitempty"`
	CountryID         *uint   `json:"country_id,omitempty"`
	CountryName       string  `json:"country_name,omitempty"`
	CommissionPercent float64 `json:"commission_percent"`
	SubscriptionType  string  `json:"subscription_type"`
	SalaryAmount      float64 `json:"salary_amount"`
	IsAssigned        bool    `json:"is_assigned"` // currently assigned to an active delivery call
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

// DeliveryAgentDetailResponse is the full delivery agent detail.
type DeliveryAgentDetailResponse struct {
	ID                  uint    `json:"id"`
	Code                string  `json:"code"`
	Login               string  `json:"login"`
	Name                string  `json:"name"`
	PhoneNumber         string  `json:"phone_number"`
	Email               string  `json:"email,omitempty"`
	Avatar              string  `json:"avatar,omitempty"`
	IDCardImage         string  `json:"id_card_image,omitempty"`
	DrivingLicenseImage string  `json:"driving_license_image,omitempty"`
	LicenseImage        string  `json:"license_image,omitempty"`
	VehicleImage        string  `json:"vehicle_image,omitempty"`
	VehicleType         string  `json:"vehicle_type,omitempty"`
	VehicleNumber       string  `json:"vehicle_number,omitempty"`
	VehicleModel        string  `json:"vehicle_model,omitempty"`
	VehicleColor        string  `json:"vehicle_color,omitempty"`
	Status              string  `json:"status"`
	IsAvailable         bool    `json:"is_available"`
	Rating              float64 `json:"rating"`
	ReviewCount         int     `json:"review_count"`
	Longitude           float64 `json:"longitude"`
	Latitude            float64 `json:"latitude"`
	CityID              *uint   `json:"city_id,omitempty"`
	CityName            string  `json:"city_name,omitempty"`
	CountryID           *uint   `json:"country_id,omitempty"`
	CountryName         string  `json:"country_name,omitempty"`
	PushToken           string  `json:"push_token,omitempty"`
	CommissionPercent   float64 `json:"commission_percent"`
	SubscriptionType    string  `json:"subscription_type"`
	SalaryAmount        float64 `json:"salary_amount"`
	SalaryCurrency      string  `json:"salary_currency"`
	IDCardExpiresAt     string  `json:"id_card_expires_at,omitempty"`
	LicenseExpiresAt    string  `json:"license_expires_at,omitempty"`
	LastChecklistAt     string  `json:"last_checklist_at,omitempty"`
	ChecklistPhoto      string  `json:"checklist_photo,omitempty"`
	IsAssigned          bool    `json:"is_assigned"`
	CurrentCallID       *uint   `json:"current_call_id,omitempty"`
	CurrentCallCode     string  `json:"current_call_code,omitempty"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

// DeliveryAgentCreateRequest creates/assigns a delivery agent to the business.
type DeliveryAgentCreateRequest struct {
	Login             string   `json:"login" form:"login" binding:"required"`
	Password          string   `json:"password" form:"password" binding:"required,min=6"`
	Name              string   `json:"name" form:"name" binding:"required"`
	PhoneNumber       string   `json:"phone_number" form:"phone_number" binding:"required"`
	Email             string   `json:"email" form:"email"`
	VehicleType       string   `json:"vehicle_type" form:"vehicle_type"` // car, motorcycle, bicycle, scooter, on_foot
	VehicleNumber     string   `json:"vehicle_number" form:"vehicle_number"`
	VehicleModel      string   `json:"vehicle_model" form:"vehicle_model"`
	VehicleColor      string   `json:"vehicle_color" form:"vehicle_color"`
	CityID            *uint    `json:"city_id,omitempty" form:"city_id"`
	CountryID         *uint    `json:"country_id,omitempty" form:"country_id"`
	CommissionPercent *float64 `json:"commission_percent,omitempty" form:"commission_percent"`
	SubscriptionType  string   `json:"subscription_type" form:"subscription_type"` // COMMISSION, MONTHLY, SALARY
	SalaryAmount      *float64 `json:"salary_amount,omitempty" form:"salary_amount"`
	SalaryCurrency    string   `json:"salary_currency" form:"salary_currency"`
}

// DeliveryAgentUpdateRequest updates delivery agent info.
type DeliveryAgentUpdateRequest struct {
	Name              *string  `json:"name,omitempty" form:"name"`
	PhoneNumber       *string  `json:"phone_number,omitempty" form:"phone_number"`
	Email             *string  `json:"email,omitempty" form:"email"`
	VehicleType       *string  `json:"vehicle_type,omitempty" form:"vehicle_type"`
	VehicleNumber     *string  `json:"vehicle_number,omitempty" form:"vehicle_number"`
	VehicleModel      *string  `json:"vehicle_model,omitempty" form:"vehicle_model"`
	VehicleColor      *string  `json:"vehicle_color,omitempty" form:"vehicle_color"`
	CityID            *uint    `json:"city_id,omitempty" form:"city_id"`
	CountryID         *uint    `json:"country_id,omitempty" form:"country_id"`
	CommissionPercent *float64 `json:"commission_percent,omitempty" form:"commission_percent"`
	SubscriptionType  *string  `json:"subscription_type,omitempty" form:"subscription_type"`
	SalaryAmount      *float64 `json:"salary_amount,omitempty" form:"salary_amount"`
	SalaryCurrency    *string  `json:"salary_currency,omitempty" form:"salary_currency"`
}

// DeliveryAgentStatusUpdateRequest toggles availability or status.
type DeliveryAgentStatusUpdateRequest struct {
	IsAvailable *bool   `json:"is_available,omitempty" form:"is_available"`
	Status      *string `json:"status,omitempty" form:"status"` // active, offline, busy, suspended, inactive
}

// DeliveryAgentAssignRequest assigns a delivery agent to a delivery call.
type DeliveryAgentAssignRequest struct {
	DeliveryCallID uint `json:"delivery_call_id" binding:"required"`
	DriverID       uint `json:"driver_id" binding:"required"`
}

// DeliveryAgentLocationUpdate updates a delivery agent's GPS location.
type DeliveryAgentLocationUpdate struct {
	Latitude  float64 `json:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" binding:"required"`
}

// DeliveryAgentStats is performance statistics for a delivery agent.
type DeliveryAgentStats struct {
	TotalDeliveries     int64   `json:"total_deliveries"`
	CompletedDeliveries int64   `json:"completed_deliveries"`
	FailedDeliveries    int64   `json:"failed_deliveries"`
	CancelledDeliveries int64   `json:"cancelled_deliveries"`
	TotalEarnings       float64 `json:"total_earnings"`
	AverageRating       float64 `json:"average_rating"`
}

// Ensure time is referenced.
var _ = time.Time{}
