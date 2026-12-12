package vendors

// VendorDeliveryAgentCreateRequest is the payload for creating a delivery agent.
type VendorDeliveryAgentCreateRequest struct {
	FirstName   string  `json:"first_name" form:"first_name" binding:"required"`
	LastName    string  `json:"last_name,omitempty" form:"last_name"`
	Phone       string  `json:"phone" form:"phone" binding:"required"`
	Email       string  `json:"email,omitempty" form:"email"`
	VehicleType string  `json:"vehicle_type,omitempty" form:"vehicle_type"`
	VehiclePlate string `json:"vehicle_plate,omitempty" form:"vehicle_plate"`
	BranchID    *uint   `json:"branch_id,omitempty" form:"branch_id"`
	IsActive    *bool   `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryAgentUpdateRequest is the payload for updating a delivery agent.
type VendorDeliveryAgentUpdateRequest struct {
	FirstName   *string `json:"first_name,omitempty" form:"first_name"`
	LastName    *string `json:"last_name,omitempty" form:"last_name"`
	Phone       *string `json:"phone,omitempty" form:"phone"`
	Email       *string `json:"email,omitempty" form:"email"`
	VehicleType *string `json:"vehicle_type,omitempty" form:"vehicle_type"`
	VehiclePlate *string `json:"vehicle_plate,omitempty" form:"vehicle_plate"`
	BranchID    *uint   `json:"branch_id,omitempty" form:"branch_id"`
	IsActive    *bool   `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryAgentStatusUpdateRequest is the payload for updating a delivery agent's status.
type VendorDeliveryAgentStatusUpdateRequest struct {
	Status       string  `json:"status" form:"status" binding:"required"`
	LocationLat  *float64                  `json:"location_lat,omitempty" form:"location_lat"`
	LocationLng  *float64                  `json:"location_lng,omitempty" form:"location_lng"`
}

// VendorDeliveryAgentLocationUpdateRequest is the payload for updating a delivery agent's location.
type VendorDeliveryAgentLocationUpdateRequest struct {
	Latitude  float64 `json:"latitude" form:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" form:"longitude" binding:"required"`
	Heading   float64 `json:"heading,omitempty" form:"heading"`
	Speed     float64 `json:"speed,omitempty" form:"speed"`
}

// VendorDeliveryAgentAssignRequest is the payload for assigning a delivery agent to an order.
type VendorDeliveryAgentAssignRequest struct {
	DeliveryAgentID uint `json:"delivery_agent_id" form:"delivery_agent_id" binding:"required"`
	OrderID         uint `json:"order_id" form:"order_id" binding:"required"`
}

// VendorDeliveryAgentStats is the statistics for a delivery agent.
type VendorDeliveryAgentStats struct {
	TotalDeliveries   int64   `json:"total_deliveries"`
	CompletedDeliveries int64 `json:"completed_deliveries"`
	CancelledDeliveries int64 `json:"cancelled_deliveries"`
	AvgDeliveryTime   float64 `json:"avg_delivery_time"` // in minutes
	TotalEarnings     float64 `json:"total_earnings"`
	Rating            float64 `json:"rating"`
}