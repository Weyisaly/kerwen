package delivery

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DeliveryCallStatusAvailable = "available"
	DeliveryCallStatusActive    = "active"
	DeliveryCallStatusInTransit = "in_transit"
	DeliveryCallStatusCompleted = "completed"
	DeliveryCallStatusFailed    = "failed"
	DeliveryCallStatusCancelled = "cancelled"
)

func NormalizeDeliveryCallStatus(status string) string {
	switch status {
	case "", "pending", DeliveryCallStatusAvailable:
		return DeliveryCallStatusAvailable
	case "accepted", "arrived_pickup", "arrived_at_pickup", DeliveryCallStatusActive:
		return DeliveryCallStatusActive
	case "intransit", "on_the_way", "arrived_dropoff", "arrived_at_dropoff", DeliveryCallStatusInTransit:
		return DeliveryCallStatusInTransit
	case DeliveryCallStatusCompleted:
		return DeliveryCallStatusCompleted
	case "failed_delivery", DeliveryCallStatusFailed:
		return DeliveryCallStatusFailed
	case DeliveryCallStatusCancelled:
		return DeliveryCallStatusCancelled
	default:
		return ""
	}
}

type DeliveryCall struct {
	gorm.Model
	Code       string                 `json:"code" form:"code" gorm:"size:36;uniqueIndex"`
	OrderID    *uint                  `json:"order_id,omitempty" form:"order_id" gorm:"index"`
	BusinessID *uint                  `json:"business_id,omitempty" form:"business_id" gorm:"index"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// LogisticsBusinessID is the delivery/logistics provider business that handles
	// this call when the caller does not have its own logistics capability
	// (LogisticsAvailable = false). If nil, the BusinessID is the logistics provider.
	LogisticsBusinessID *uint                  `json:"logistics_business_id,omitempty" form:"logistics_business_id" gorm:"index"`
	LogisticsBusiness   *users.BusinessAccount `json:"logistics_business,omitempty" gorm:"foreignKey:LogisticsBusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	VehicleID           *uint                  `json:"vehicle_id,omitempty" form:"vehicle_id" gorm:"index"`
	Sequence            int                    `json:"sequence,omitempty" form:"sequence" gorm:"default:0"`
	ETA                 *time.Time             `json:"eta,omitempty" form:"eta" gorm:"index"`

	Tier           DeliveryTier  `json:"tier" form:"tier" gorm:"type:varchar(32);default:'STANDARD';index"`
	DeliveryRateID *uint         `json:"delivery_rate_id,omitempty" form:"delivery_rate_id" gorm:"index"`
	DeliveryRate   *DeliveryRate `json:"delivery_rate,omitempty" gorm:"foreignKey:DeliveryRateID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// ----- Origin (Alnylýan ýer) -----
	OriginCityID    *uint          `json:"origin_city_id,omitempty" form:"origin_city_id" gorm:"index"`
	OriginCity      *location.City `json:"origin_city,omitempty" gorm:"foreignKey:OriginCityID;references:ID"`
	OriginZoneID    *uint          `json:"origin_zone_id,omitempty" form:"origin_zone_id" gorm:"index"`
	OriginZone      *DeliveryZone  `json:"origin_zone,omitempty" gorm:"foreignKey:OriginZoneID;references:ID"`
	PickupLatitude  float64        `json:"pickup_latitude" form:"pickup_latitude"`
	PickupLongitude float64        `json:"pickup_longitude" form:"pickup_longitude"`
	Address         string         `json:"address" form:"address" gorm:"size:500"`

	// ----- Destination (Eltip berilýän ýer) -----
	DestCityID    *uint          `json:"dest_city_id,omitempty" form:"dest_city_id" gorm:"index"`
	DestCity      *location.City `json:"dest_city,omitempty" gorm:"foreignKey:DestCityID;references:ID"`
	DestZoneID    *uint          `json:"dest_zone_id,omitempty" form:"dest_zone_id" gorm:"index"`
	DestZone      *DeliveryZone  `json:"dest_zone,omitempty" gorm:"foreignKey:DestZoneID;references:ID"`
	DestLatitude  float64        `json:"dest_latitude" form:"dest_latitude"`
	DestLongitude float64        `json:"dest_longitude" form:"dest_longitude"`
	DestAddress   string         `json:"dest_address" form:"dest_address" gorm:"size:500"`

	// ----- Pricing -----
	WeightKg           float64            `json:"weight_kg" form:"weight_kg" gorm:"type:numeric(8,2);default:1.0"`
	DistanceKm         float64            `json:"distance_km" form:"distance_km" gorm:"type:numeric(8,2);default:0.0"`
	IsNightDelivery    bool               `json:"is_night_delivery" form:"is_night_delivery" gorm:"default:false;index"`
	HasPackaging       bool               `json:"has_packaging" form:"has_packaging" gorm:"default:false;index"`
	IsDoorstepDelivery bool               `json:"is_doorstep_delivery" form:"is_doorstep_delivery" gorm:"default:false;index"`
	DeliveryFee        float64            `json:"delivery_fee" form:"delivery_fee" gorm:"type:numeric(14,2);not null;default:0"`
	CurrencyCode       string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency           *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	// ----- Courier & Customer -----
	Description   string               `json:"description" form:"description" gorm:"size:500"`
	Status        string               `json:"status" form:"status" gorm:"size:24;index;not null;default:'available'"`
	DriverID      *uint                `json:"driver_id,omitempty" form:"driver_id" gorm:"index"`
	Driver        *users.DeliveryAgent `json:"delivery_agent,omitempty" gorm:"foreignKey:DriverID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CustomerID    *uint                `json:"customer_id,omitempty" form:"customer_id" gorm:"index"`
	CustomerName  string               `json:"customer_name" form:"customer_name" gorm:"size:120"`
	CustomerPhone string               `json:"customer_phone" form:"customer_phone" gorm:"size:40"`

	// ----- Cash & Settlement -----
	AgentPaidCashAtPickup     bool    `json:"agent_paid_cash_at_pickup" form:"agent_paid_cash_at_pickup" gorm:"default:true"`
	TotalCustomerCollect      float64 `json:"total_customer_collect" form:"total_customer_collect" gorm:"type:numeric(14,2);default:0"`
	SettlementMethod          string  `json:"settlement_method" form:"settlement_method" gorm:"size:32;default:'DIRECT_CASH'"`
	CashCollectedFromCustomer float64 `json:"cash_collected_from_customer" form:"cash_collected_from_customer" gorm:"type:numeric(14,2);default:0"`
	AgentNetEarnings          float64 `json:"agent_net_earnings" form:"agent_net_earnings" gorm:"type:numeric(14,2);default:0"`
	PlatformCommission        float64 `json:"platform_commission" form:"platform_commission" gorm:"type:numeric(14,2);default:0"`
	SubscriptionType          string  `json:"subscription_type,omitempty" form:"subscription_type" gorm:"size:32;index"` // COMMISSION, MONTHLY, SALARY

	// ----- Proof, Fail & Timestamps -----
	ProofPhoto   string     `json:"proof_photo,omitempty" form:"proof_photo" gorm:"size:500"`
	FailReason   string     `json:"fail_reason,omitempty" form:"fail_reason" gorm:"size:32;index"`
	FailNote     string     `json:"fail_note,omitempty" form:"fail_note" gorm:"size:500"`
	ScheduledFor *time.Time `json:"scheduled_for,omitempty" form:"scheduled_for" gorm:"index"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty" gorm:"index"`
	CompletedAt  *time.Time `json:"completed_at,omitempty" gorm:"index"`
}

func (c *DeliveryCall) BeforeCreate(_ *gorm.DB) error {
	if c.Code == "" {
		c.Code = uuid.NewString()
	}
	if status := NormalizeDeliveryCallStatus(c.Status); status != "" {
		c.Status = status
	}
	return nil
}

type DeliveryCallDriverView struct {
	DeliveryCall
	VendorName string `json:"vendor_name"`
}
