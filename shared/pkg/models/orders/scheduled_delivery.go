package orders

import (
	"time"

	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// DeliveryTimeSlot represents a delivery time slot.
type DeliveryTimeSlot struct {
	gorm.Model

	BusinessID uint  `json:"business_id" form:"business_id" gorm:"index;not null"`
	BranchID   *uint `json:"branch_id,omitempty" form:"branch_id" gorm:"index"`

	// Slot definition
	Name        string `json:"name" form:"name" gorm:"size:120;not null"` // e.g., "Morning 9-11", "Lunch 12-14"
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	// Time window
	StartTime string `json:"start_time" form:"start_time" gorm:"size:8;not null"` // HH:MM
	EndTime   string `json:"end_time" form:"end_time" gorm:"size:8;not null"`     // HH:MM

	// Days of week (0=Sunday, 1=Monday...)
	DaysOfWeek []int `json:"days_of_week" gorm:"type:jsonb"` // [1,2,3,4,5] for Mon-Fri

	// Capacity
	MaxOrdersPerSlot int `json:"max_orders_per_slot" form:"max_orders_per_slot" gorm:"default:20"`
	CurrentOrders    int `json:"current_orders" gorm:"default:0"`

	// Pricing
	DeliveryFee      float64 `json:"delivery_fee" form:"delivery_fee" gorm:"type:decimal(14,2);default:0"`
	MinOrderAmount   float64 `json:"min_order_amount" form:"min_order_amount" gorm:"type:decimal(14,2);default:0"`
	FreeDeliveryFrom float64 `json:"free_delivery_from" form:"free_delivery_from" gorm:"type:decimal(14,2);default:0"`

	// Restrictions
	OrderTypes         []string `json:"order_types,omitempty" gorm:"type:jsonb"`                              // DELIVERY, PICKUP
	MinLeadTimeMinutes int      `json:"min_lead_time_minutes" form:"min_lead_time_minutes" gorm:"default:60"` // Min time before slot
	MaxAdvanceDays     int      `json:"max_advance_days" form:"max_advance_days" gorm:"default:30"`           // Max days in advance

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsDefault bool `json:"is_default" form:"is_default" gorm:"default:false"`

	SortOrder int `json:"sort_order" form:"sort_order" gorm:"default:0;index"`

	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (s *DeliveryTimeSlot) BeforeCreate(tx *gorm.DB) error {
	if len(s.DaysOfWeek) == 0 {
		s.DaysOfWeek = []int{1, 2, 3, 4, 5, 6, 0} // All days
	}
	return nil
}

// IsAvailableForDate checks if the slot is available for a specific date.
func (s *DeliveryTimeSlot) IsAvailableForDate(date time.Time) bool {
	if !s.IsActive {
		return false
	}
	weekday := int(date.Weekday())
	for _, d := range s.DaysOfWeek {
		if d == weekday {
			return true
		}
	}
	return false
}

// GetCapacityRemaining returns remaining capacity for a date.
func (s *DeliveryTimeSlot) GetCapacityRemaining(db *gorm.DB, date time.Time) int {
	if !s.IsAvailableForDate(date) {
		return 0
	}

	// Count orders for this slot on this date
	var count int64
	db.Model(&ScheduledDelivery{}).
		Where("business_id = ? AND time_slot_id = ? AND delivery_date = ? AND status IN ?",
			s.BusinessID, s.ID, date.Format("2006-01-02"),
			[]string{"PENDING", "CONFIRMED", "PREPARING", "OUT_FOR_DELIVERY"}).
		Count(&count)

	remaining := s.MaxOrdersPerSlot - int(count)
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}

// ==================== SCHEDULED DELIVERY ====================

// ScheduledDeliveryStatus represents the status of a scheduled delivery.
type ScheduledDeliveryStatus string

const (
	ScheduledDeliveryStatusPending        ScheduledDeliveryStatus = "PENDING"   // Scheduled, awaiting confirmation
	ScheduledDeliveryStatusConfirmed      ScheduledDeliveryStatus = "CONFIRMED" // Business confirmed
	ScheduledDeliveryStatusPreparing      ScheduledDeliveryStatus = "PREPARING" // Being prepared
	ScheduledDeliveryStatusReady          ScheduledDeliveryStatus = "READY"     // Ready for pickup/delivery
	ScheduledDeliveryStatusOutForDelivery ScheduledDeliveryStatus = "OUT_FOR_DELIVERY"
	ScheduledDeliveryStatusDelivered      ScheduledDeliveryStatus = "DELIVERED"
	ScheduledDeliveryStatusCancelled      ScheduledDeliveryStatus = "CANCELLED"
	ScheduledDeliveryStatusFailed         ScheduledDeliveryStatus = "FAILED"      // Failed to deliver
	ScheduledDeliveryStatusRescheduled    ScheduledDeliveryStatus = "RESCHEDULED" // Moved to another slot
)

// ScheduledDelivery represents a scheduled delivery for an order.
type ScheduledDelivery struct {
	gorm.Model

	OrderID uint `json:"order_id" form:"order_id" gorm:"uniqueIndex;not null"`

	BusinessID uint  `json:"business_id" form:"business_id" gorm:"index;not null"`
	BranchID   *uint `json:"branch_id,omitempty" form:"branch_id" gorm:"index"`

	// Time slot
	TimeSlotID uint              `json:"time_slot_id" form:"time_slot_id" gorm:"index;not null"`
	TimeSlot   *DeliveryTimeSlot `json:"time_slot,omitempty" gorm:"foreignKey:TimeSlotID;references:ID"`

	// Delivery date
	DeliveryDate time.Time `json:"delivery_date" form:"delivery_date" gorm:"index;not null"`

	// Time window (resolved from slot + date)
	WindowStart time.Time `json:"window_start" gorm:"index;not null"`
	WindowEnd   time.Time `json:"window_end" gorm:"index;not null"`

	// Status
	Status ScheduledDeliveryStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"`

	// Delivery details
	DeliveryAddressID    *uint     `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	DeliveryInstructions string    `json:"delivery_instructions,omitempty" form:"delivery_instructions" gorm:"size:500"`
	DeliveryType         OrderType `json:"delivery_type" form:"delivery_type" gorm:"size:32;default:'DELIVERY'"`

	// Courier assignment
	DeliveryAgentID *uint      `json:"delivery_agent_id,omitempty" form:"delivery_agent_id" gorm:"index"`
	AssignedAt      *time.Time `json:"assigned_at,omitempty" gorm:"index"`

	// Timing
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty" gorm:"index"`
	PreparedAt  *time.Time `json:"prepared_at,omitempty" gorm:"index"`
	PickedUpAt  *time.Time `json:"picked_up_at,omitempty" gorm:"index"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty" gorm:"index"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty" gorm:"index"`

	// Rescheduling
	RescheduledFromID *uint      `json:"rescheduled_from_id,omitempty" form:"rescheduled_from_id" gorm:"index"`
	RescheduledAt     *time.Time `json:"rescheduled_at,omitempty" gorm:"index"`
	RescheduleReason  string     `json:"reschedule_reason,omitempty" form:"reschedule_reason" gorm:"size:500"`

	// Notifications
	CustomerNotified bool `json:"customer_notified" gorm:"default:false"`
	ReminderSent     bool `json:"reminder_sent" gorm:"default:false"` // 1 hour before

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relationships (populated via Preload)
	DeliveryAddress *users.UserAddress     `json:"delivery_address,omitempty" gorm:"foreignKey:DeliveryAddressID;references:ID"`
	DeliveryAgent   *users.DeliveryAgent   `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Business        *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID"`
	Branch          *users.BusinessBranch  `json:"branch,omitempty" gorm:"foreignKey:BranchID;references:ID"`
	Order           *Order                 `json:"order,omitempty" gorm:"foreignKey:OrderID;references:ID"`
}

func (s *ScheduledDelivery) BeforeCreate(tx *gorm.DB) error {
	if s.Status == "" {
		s.Status = ScheduledDeliveryStatusPending
	}
	return nil
}

// CanReschedule checks if the delivery can be rescheduled.
func (s *ScheduledDelivery) CanReschedule() bool {
	return s.Status == ScheduledDeliveryStatusPending || s.Status == ScheduledDeliveryStatusConfirmed
}

// Reschedule reschedules the delivery to a new slot/date.
func (s *ScheduledDelivery) Reschedule(db *gorm.DB, newSlotID uint, newDate time.Time, reason string) error {
	if !s.CanReschedule() {
		return gorm.ErrInvalidData
	}

	// Check new slot availability
	var newSlot DeliveryTimeSlot
	if err := db.First(&newSlot, newSlotID).Error; err != nil {
		return err
	}

	if newSlot.GetCapacityRemaining(db, newDate) <= 0 {
		return gorm.ErrInvalidData // Slot full
	}

	// Create rescheduled record
	rescheduled := &ScheduledDelivery{
		OrderID:              s.OrderID,
		BusinessID:           s.BusinessID,
		BranchID:             s.BranchID,
		TimeSlotID:           newSlotID,
		DeliveryDate:         newDate,
		WindowStart:          time.Date(newDate.Year(), newDate.Month(), newDate.Day(), parseTime(newSlot.StartTime), 0, 0, 0, newDate.Location()),
		WindowEnd:            time.Date(newDate.Year(), newDate.Month(), newDate.Day(), parseTime(newSlot.EndTime), 0, 0, 0, newDate.Location()),
		Status:               ScheduledDeliveryStatusPending,
		DeliveryAddressID:    s.DeliveryAddressID,
		DeliveryInstructions: s.DeliveryInstructions,
		DeliveryType:         s.DeliveryType,
		RescheduledFromID:    &s.ID,
		RescheduledAt:        utils.PtrTime(time.Now().UTC()),
		RescheduleReason:     reason,
	}

	if err := db.Create(rescheduled).Error; err != nil {
		return err
	}

	// Update current
	now := time.Now().UTC()
	s.Status = ScheduledDeliveryStatusRescheduled
	s.RescheduledAt = &now
	s.RescheduleReason = reason

	return db.Save(s).Error
}

// Cancel cancels the scheduled delivery.
func (s *ScheduledDelivery) Cancel(db *gorm.DB, reason string) error {
	if s.Status == ScheduledDeliveryStatusDelivered || s.Status == ScheduledDeliveryStatusCancelled {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	s.Status = ScheduledDeliveryStatusCancelled
	s.CancelledAt = &now
	s.Metadata = datatypes.NewJSONType(map[string]any{
		"cancellation_reason": reason,
		"cancelled_at":        now,
	})

	return db.Save(s).Error
}

// Confirm confirms the scheduled delivery (by business).
func (s *ScheduledDelivery) Confirm(db *gorm.DB) error {
	if s.Status != ScheduledDeliveryStatusPending {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	s.Status = ScheduledDeliveryStatusConfirmed
	s.ConfirmedAt = &now

	return db.Save(s).Error
}

// StartPreparing marks the delivery as being prepared.
func (s *ScheduledDelivery) StartPreparing(db *gorm.DB) error {
	if s.Status != ScheduledDeliveryStatusConfirmed {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	s.Status = ScheduledDeliveryStatusPreparing
	s.PreparedAt = &now

	return db.Save(s).Error
}

// MarkReady marks the delivery as ready for pickup/delivery.
func (s *ScheduledDelivery) MarkReady(db *gorm.DB) error {
	if s.Status != ScheduledDeliveryStatusPreparing {
		return gorm.ErrInvalidData
	}

	s.Status = ScheduledDeliveryStatusReady

	return db.Save(s).Error
}

// AssignCourier assigns a courier to the delivery.
func (s *ScheduledDelivery) AssignCourier(db *gorm.DB, agentID uint) error {
	if s.Status != ScheduledDeliveryStatusConfirmed && s.Status != ScheduledDeliveryStatusReady {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	s.DeliveryAgentID = &agentID
	s.AssignedAt = &now

	if s.Status == ScheduledDeliveryStatusReady {
		s.Status = ScheduledDeliveryStatusOutForDelivery
	}

	return db.Save(s).Error
}

// Deliver marks the delivery as delivered.
func (s *ScheduledDelivery) Deliver(db *gorm.DB, proofPhoto string) error {
	if s.Status != ScheduledDeliveryStatusOutForDelivery && s.Status != ScheduledDeliveryStatusReady {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	s.Status = ScheduledDeliveryStatusDelivered
	s.DeliveredAt = &now

	if proofPhoto != "" {
		s.Metadata = datatypes.NewJSONType(map[string]any{
			"proof_photo":  proofPhoto,
			"delivered_at": now,
		})
	}

	return db.Save(s).Error
}

// ==================== HELPER FUNCTIONS ====================

func parseTime(timeStr string) int {
	// Parse HH:MM and return minutes since midnight
	if len(timeStr) != 5 || timeStr[2] != ':' {
		return 0
	}
	h := int(timeStr[0]-'0')*10 + int(timeStr[1]-'0')
	m := int(timeStr[3]-'0')*10 + int(timeStr[4]-'0')
	return h*60 + m
}

// ==================== SCHEDULED DELIVERY SERVICE ====================

// ScheduledDeliveryService manages scheduled deliveries.
type ScheduledDeliveryService struct {
	db *gorm.DB
}

func NewScheduledDeliveryService(db *gorm.DB) *ScheduledDeliveryService {
	return &ScheduledDeliveryService{db: db}
}

// CreateTimeSlot creates a new delivery time slot.
func (s *ScheduledDeliveryService) CreateTimeSlot(slot *DeliveryTimeSlot) error {
	return s.db.Create(slot).Error
}

// UpdateTimeSlot updates a delivery time slot.
func (s *ScheduledDeliveryService) UpdateTimeSlot(slotID uint, updates map[string]any) error {
	return s.db.Model(&DeliveryTimeSlot{}).Where("id = ?", slotID).Updates(updates).Error
}

// DeleteTimeSlot deletes a delivery time slot.
func (s *ScheduledDeliveryService) DeleteTimeSlot(slotID uint) error {
	return s.db.Delete(&DeliveryTimeSlot{}, slotID).Error
}

// GetTimeSlots returns delivery time slots for a business.
func (s *ScheduledDeliveryService) GetTimeSlots(businessID uint, branchID *uint, activeOnly bool) ([]DeliveryTimeSlot, error) {
	q := s.db.Where("business_id = ?", businessID)
	if branchID != nil {
		q = q.Where("branch_id = ? OR branch_id IS NULL", *branchID)
	}
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	q = q.Order("sort_order ASC, start_time ASC")

	var slots []DeliveryTimeSlot
	q.Find(&slots)
	return slots, nil
}

// GetAvailableSlots returns available slots for a date range.
func (s *ScheduledDeliveryService) GetAvailableSlots(businessID uint, branchID *uint, startDate, endDate time.Time) (map[string][]DeliverySlotAvailability, error) {
	slots, err := s.GetTimeSlots(businessID, branchID, true)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]DeliverySlotAvailability)

	for d := startDate; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		dateStr := d.Format("2006-01-02")
		var daySlots []DeliverySlotAvailability

		for _, slot := range slots {
			if !slot.IsAvailableForDate(d) {
				continue
			}

			remaining := slot.GetCapacityRemaining(s.db, d)
			if remaining > 0 {
				daySlots = append(daySlots, DeliverySlotAvailability{
					SlotID:           slot.ID,
					Name:             slot.Name,
					StartTime:        slot.StartTime,
					EndTime:          slot.EndTime,
					DeliveryFee:      slot.DeliveryFee,
					MinOrderAmount:   slot.MinOrderAmount,
					FreeDeliveryFrom: slot.FreeDeliveryFrom,
					Capacity:         slot.MaxOrdersPerSlot,
					Remaining:        remaining,
				})
			}
		}

		if len(daySlots) > 0 {
			result[dateStr] = daySlots
		}
	}

	return result, nil
}

type DeliverySlotAvailability struct {
	SlotID           uint    `json:"slot_id"`
	Name             string  `json:"name"`
	StartTime        string  `json:"start_time"`
	EndTime          string  `json:"end_time"`
	DeliveryFee      float64 `json:"delivery_fee"`
	MinOrderAmount   float64 `json:"min_order_amount"`
	FreeDeliveryFrom float64 `json:"free_delivery_from"`
	Capacity         int     `json:"capacity"`
	Remaining        int     `json:"remaining"`
}

// CreateScheduledDelivery creates a scheduled delivery for an order.
func (s *ScheduledDeliveryService) CreateScheduledDelivery(delivery *ScheduledDelivery) error {
	// Validate slot capacity
	var slot DeliveryTimeSlot
	if err := s.db.First(&slot, delivery.TimeSlotID).Error; err != nil {
		return err
	}

	if slot.GetCapacityRemaining(s.db, delivery.DeliveryDate) <= 0 {
		return gorm.ErrInvalidData // Slot full
	}

	// Set window times
	delivery.WindowStart = time.Date(
		delivery.DeliveryDate.Year(), delivery.DeliveryDate.Month(), delivery.DeliveryDate.Day(),
		parseTime(slot.StartTime), 0, 0, 0, delivery.DeliveryDate.Location())
	delivery.WindowEnd = time.Date(
		delivery.DeliveryDate.Year(), delivery.DeliveryDate.Month(), delivery.DeliveryDate.Day(),
		parseTime(slot.EndTime), 0, 0, 0, delivery.DeliveryDate.Location())

	return s.db.Create(delivery).Error
}

// GetScheduledDelivery returns a scheduled delivery by order ID.
func (s *ScheduledDeliveryService) GetScheduledDelivery(orderID uint) (*ScheduledDelivery, error) {
	var delivery ScheduledDelivery
	err := s.db.Where("order_id = ?", orderID).
		Preload("TimeSlot").
		Preload("DeliveryAddress").
		Preload("DeliveryAgent").
		First(&delivery).Error
	return &delivery, err
}

// GetScheduledDeliveries returns scheduled deliveries for a business/date.
func (s *ScheduledDeliveryService) GetScheduledDeliveries(businessID uint, date time.Time, status *ScheduledDeliveryStatus, page, limit int) ([]ScheduledDelivery, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	offset := (page - 1) * limit

	q := s.db.Where("business_id = ? AND delivery_date = ?", businessID, date.Format("2006-01-02")).
		Preload("TimeSlot").
		Preload("DeliveryAgent").
		Order("window_start ASC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&ScheduledDelivery{}).Count(&total)

	var deliveries []ScheduledDelivery
	q.Limit(limit).Offset(offset).Find(&deliveries)

	return deliveries, total, nil
}

// GetCustomerScheduledDeliveries returns scheduled deliveries for a customer.
func (s *ScheduledDeliveryService) GetCustomerScheduledDeliveries(customerID uint, status *ScheduledDeliveryStatus, page, limit int) ([]ScheduledDelivery, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := s.db.Joins("JOIN orders ON orders.id = scheduled_deliveries.order_id").
		Where("orders.customer_id = ?", customerID).
		Preload("TimeSlot").
		Preload("Business").
		Preload("DeliveryAgent").
		Order("delivery_date ASC, window_start ASC")

	if status != nil {
		q = q.Where("scheduled_deliveries.status = ?", *status)
	}

	var total int64
	q.Model(&ScheduledDelivery{}).Count(&total)

	var deliveries []ScheduledDelivery
	q.Limit(limit).Offset(offset).Find(&deliveries)

	return deliveries, total, nil
}

// RescheduleDelivery reschedules a delivery.
func (s *ScheduledDeliveryService) RescheduleDelivery(deliveryID uint, newSlotID uint, newDate time.Time, reason string) error {
	var delivery ScheduledDelivery
	if err := s.db.First(&delivery, deliveryID).Error; err != nil {
		return err
	}

	return delivery.Reschedule(s.db, newSlotID, newDate, reason)
}

// CancelDelivery cancels a scheduled delivery.
func (s *ScheduledDeliveryService) CancelDelivery(deliveryID uint, reason string) error {
	var delivery ScheduledDelivery
	if err := s.db.First(&delivery, deliveryID).Error; err != nil {
		return err
	}
	return delivery.Cancel(s.db, reason)
}

// ProcessReminders sends reminders for upcoming deliveries (cron job).
func (s *ScheduledDeliveryService) ProcessReminders() error {
	now := time.Now().UTC()
	reminderWindow := now.Add(1 * time.Hour)

	var deliveries []ScheduledDelivery
	s.db.Where("status IN ? AND window_start <= ? AND window_start > ? AND reminder_sent = ?",
		[]ScheduledDeliveryStatus{ScheduledDeliveryStatusConfirmed, ScheduledDeliveryStatusPreparing, ScheduledDeliveryStatusReady},
		reminderWindow, now, false).
		Find(&deliveries)

	for _, delivery := range deliveries {
		// TODO: Send push notification / SMS reminder
		// "Your delivery is scheduled for today at {{window_start}}"

		delivery.ReminderSent = true
		s.db.Save(&delivery)
	}

	return nil
}

// ProcessUpcomingDeliveries moves pending deliveries to confirmed (cron job).
func (s *ScheduledDeliveryService) ProcessUpcomingDeliveries() error {
	now := time.Now().UTC()
	cutoff := now.Add(2 * time.Hour) // Auto-confirm 2 hours before window

	var deliveries []ScheduledDelivery
	s.db.Where("status = ? AND window_start <= ?", ScheduledDeliveryStatusPending, cutoff).
		Find(&deliveries)

	for _, delivery := range deliveries {
		delivery.Confirm(s.db)
	}

	return nil
}

// CleanupOldDeliveries archives old deliveries (cron job).
func (s *ScheduledDeliveryService) CleanupOldDeliveries(olderThanDays int) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -olderThanDays)
	return s.db.Where("delivery_date < ? AND status IN ?", cutoff.Format("2006-01-02"),
		[]ScheduledDeliveryStatus{ScheduledDeliveryStatusDelivered, ScheduledDeliveryStatusCancelled}).
		Delete(&ScheduledDelivery{}).Error
}
