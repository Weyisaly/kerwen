package notifications

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PushProvider represents the push notification provider.
type PushProvider string

const (
	PushProviderFirebase PushProvider = "FIREBASE" // FCM
	PushProviderAPNs     PushProvider = "APNS"     // Apple Push Notification Service
	PushProviderWebPush  PushProvider = "WEBPUSH"  // Web Push Protocol
	PushProviderExpo     PushProvider = "EXPO"     // Expo push service
)

// PushDevice represents a customer's device registered for push notifications.
type PushDevice struct {
	gorm.Model

	CustomerID  uint         `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Token       string       `json:"token" form:"token" gorm:"size:512;uniqueIndex;not null"` // FCM token, APNs device token, etc.
	Provider    PushProvider `json:"provider" form:"provider" gorm:"size:32;not null;index"`
	Platform    string       `json:"platform" form:"platform" gorm:"size:32"` // ios, android, web
	AppVersion  string       `json:"app_version" form:"app_version" gorm:"size:32"`
	DeviceModel string       `json:"device_model" form:"device_model" gorm:"size:120"`
	OSVersion   string       `json:"os_version" form:"os_version" gorm:"size:32"`

	IsActive   bool       `json:"is_active" form:"is_active" gorm:"default:true;index"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty" gorm:"index"`

	// Topic subscriptions (for Firebase topics)
	Topics datatypes.JSONType[[]string] `json:"topics,omitempty" gorm:"type:jsonb"`
}

func (d *PushDevice) BeforeCreate(tx *gorm.DB) error {
	return nil
}

// RegisterDevice registers or updates a push device for a customer.
func RegisterDevice(db *gorm.DB, customerID uint, token string, provider PushProvider, platform, appVersion, deviceModel, osVersion string) (*PushDevice, error) {
	var device PushDevice
	err := db.Where("customer_id = ? AND token = ?", customerID, token).First(&device).Error
	if err == nil {
		// Update existing
		device.Provider = provider
		device.Platform = platform
		device.AppVersion = appVersion
		device.DeviceModel = deviceModel
		device.OSVersion = osVersion
		device.IsActive = true
		now := time.Now().UTC()
		device.LastUsedAt = &now
		if err := db.Save(&device).Error; err != nil {
			return nil, err
		}
		return &device, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	// Create new
	device = PushDevice{
		CustomerID:  customerID,
		Token:       token,
		Provider:    provider,
		Platform:    platform,
		AppVersion:  appVersion,
		DeviceModel: deviceModel,
		OSVersion:   osVersion,
		IsActive:    true,
	}
	if err := db.Create(&device).Error; err != nil {
		return nil, err
	}
	return &device, nil
}

// UnregisterDevice deactivates a push device.
func UnregisterDevice(db *gorm.DB, customerID uint, token string) error {
	return db.Model(&PushDevice{}).
		Where("customer_id = ? AND token = ?", customerID, token).
		Updates(map[string]any{
			"is_active": false,
		}).Error
}

// GetActiveDevices returns all active devices for a customer.
func GetActiveDevices(db *gorm.DB, customerID uint) ([]PushDevice, error) {
	var devices []PushDevice
	err := db.Where("customer_id = ? AND is_active = ?", customerID, true).Find(&devices).Error
	return devices, err
}

// GetDevicesByProvider returns devices for a specific provider.
func GetDevicesByProvider(db *gorm.DB, customerID uint, provider PushProvider) ([]PushDevice, error) {
	var devices []PushDevice
	err := db.Where("customer_id = ? AND provider = ? AND is_active = ?", customerID, provider, true).Find(&devices).Error
	return devices, err
}

// CleanupInactiveDevices removes devices not used for a long time (cron job).
func CleanupInactiveDevices(db *gorm.DB, olderThan time.Duration) error {
	cutoff := time.Now().UTC().Add(-olderThan)
	return db.Where("last_used_at < ? OR (last_used_at IS NULL AND created_at < ?)", cutoff, cutoff).
		Delete(&PushDevice{}).Error
}

// ==================== PUSH NOTIFICATION ====================

// PushPriority represents the priority of a push notification.
type PushPriority string

const (
	PushPriorityHigh   PushPriority = "HIGH"   // Immediate delivery
	PushPriorityNormal PushPriority = "NORMAL" // Standard delivery
	PushPriorityLow    PushPriority = "LOW"    // Batched delivery
)

// PushNotificationStatus represents the status of a push notification.
type PushNotificationStatus string

const (
	PushStatusPending   PushNotificationStatus = "PENDING"
	PushStatusSent      PushNotificationStatus = "SENT"
	PushStatusDelivered PushNotificationStatus = "DELIVERED"
	PushStatusFailed    PushNotificationStatus = "FAILED"
	PushStatusCancelled PushNotificationStatus = "CANCELLED"
)

// PushNotification represents a push notification to be sent.
type PushNotification struct {
	gorm.Model

	CustomerID uint `json:"customer_id" form:"customer_id" gorm:"index;not null"`

	// Targeting
	DeviceTokens []string     `json:"device_tokens,omitempty" gorm:"type:jsonb"`         // Specific tokens (empty = all customer devices)
	Provider     PushProvider `json:"provider,omitempty" form:"provider" gorm:"size:32"` // Specific provider (empty = all)
	Topics       []string     `json:"topics,omitempty" gorm:"type:jsonb"`                // Firebase topics

	// Content
	Title    string `json:"title" form:"title" gorm:"size:256;not null"`
	Body     string `json:"body" form:"body" gorm:"type:text;not null"`
	ImageURL string `json:"image_url,omitempty" form:"image_url" gorm:"size:512"`
	IconURL  string `json:"icon_url,omitempty" form:"icon_url" gorm:"size:512"`
	Sound    string `json:"sound,omitempty" form:"sound" gorm:"size:64"` // default, custom sound name
	Badge    int    `json:"badge,omitempty" form:"badge"`                // iOS badge number

	// Action
	ClickAction string                             `json:"click_action,omitempty" form:"click_action" gorm:"size:256"` // Deep link or action
	Data        datatypes.JSONType[map[string]any] `json:"data,omitempty" gorm:"type:jsonb"`                           // Custom data payload

	// Scheduling
	Priority    PushPriority `json:"priority" form:"priority" gorm:"size:32;default:'NORMAL'"`
	ScheduledAt *time.Time   `json:"scheduled_at,omitempty" form:"scheduled_at" gorm:"index"`
	ExpiresAt   *time.Time   `json:"expires_at,omitempty" form:"expires_at" gorm:"index"` // TTL for delivery
	TimeToLive  int          `json:"time_to_live,omitempty" form:"time_to_live"`          // Seconds

	// Tracking
	Status       PushNotificationStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"`
	SentAt       *time.Time             `json:"sent_at,omitempty" gorm:"index"`
	DeliveredAt  *time.Time             `json:"delivered_at,omitempty" gorm:"index"`
	FailedAt     *time.Time             `json:"failed_at,omitempty" gorm:"index"`
	FailedReason string                 `json:"failed_reason,omitempty" form:"failed_reason" gorm:"size:500"`

	// Provider response
	ProviderMessageIDs datatypes.JSONType[[]string]       `json:"provider_message_ids,omitempty" gorm:"type:jsonb"`
	ProviderResponse   datatypes.JSONType[map[string]any] `json:"provider_response,omitempty" gorm:"type:jsonb"`

	// Metadata
	CampaignID *uint                              `json:"campaign_id,omitempty" form:"campaign_id" gorm:"index"`
	TemplateID *uint                              `json:"template_id,omitempty" form:"template_id" gorm:"index"`
	Metadata   datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (n *PushNotification) BeforeCreate(tx *gorm.DB) error {
	if n.Priority == "" {
		n.Priority = PushPriorityNormal
	}
	return nil
}

// CreateNotification creates a new push notification.
func CreateNotification(db *gorm.DB, notification *PushNotification) error {
	return db.Create(notification).Error
}

// CreateNotificationForCustomer creates a notification for all active devices of a customer.
func CreateNotificationForCustomer(db *gorm.DB, customerID uint, title, body string, data map[string]any, options ...NotificationOption) (*PushNotification, error) {
	opts := &NotificationOptions{}
	for _, o := range options {
		o(opts)
	}

	notification := &PushNotification{
		CustomerID:  customerID,
		Title:       title,
		Body:        body,
		Data:        datatypes.NewJSONType(data),
		Priority:    opts.Priority,
		ScheduledAt: opts.ScheduledAt,
		ExpiresAt:   opts.ExpiresAt,
		ClickAction: opts.ClickAction,
		ImageURL:    opts.ImageURL,
		IconURL:     opts.IconURL,
		Sound:       opts.Sound,
		Badge:       opts.Badge,
		CampaignID:  opts.CampaignID,
		TemplateID:  opts.TemplateID,
		Metadata:    datatypes.NewJSONType(opts.Metadata),
	}

	if err := db.Create(notification).Error; err != nil {
		return nil, err
	}
	return notification, nil
}

// NotificationOption configures notification creation.
type NotificationOptions struct {
	Priority    PushPriority
	ScheduledAt *time.Time
	ExpiresAt   *time.Time
	ClickAction string
	ImageURL    string
	IconURL     string
	Sound       string
	Badge       int
	CampaignID  *uint
	TemplateID  *uint
	Metadata    map[string]any
}

type NotificationOption func(*NotificationOptions)

func WithPriority(priority PushPriority) NotificationOption {
	return func(o *NotificationOptions) { o.Priority = priority }
}

func WithScheduledAt(t *time.Time) NotificationOption {
	return func(o *NotificationOptions) { o.ScheduledAt = t }
}

func WithExpiresAt(t *time.Time) NotificationOption {
	return func(o *NotificationOptions) { o.ExpiresAt = t }
}

func WithClickAction(action string) NotificationOption {
	return func(o *NotificationOptions) { o.ClickAction = action }
}

func WithImageURL(url string) NotificationOption {
	return func(o *NotificationOptions) { o.ImageURL = url }
}

func WithIconURL(url string) NotificationOption {
	return func(o *NotificationOptions) { o.IconURL = url }
}

func WithSound(sound string) NotificationOption {
	return func(o *NotificationOptions) { o.Sound = sound }
}

func WithBadge(badge int) NotificationOption {
	return func(o *NotificationOptions) { o.Badge = badge }
}

func WithCampaignID(id uint) NotificationOption {
	return func(o *NotificationOptions) { o.CampaignID = &id }
}

func WithTemplateID(id uint) NotificationOption {
	return func(o *NotificationOptions) { o.TemplateID = &id }
}

func WithMetadata(metadata map[string]any) NotificationOption {
	return func(o *NotificationOptions) { o.Metadata = metadata }
}

// GetPendingNotifications returns notifications ready to be sent.
func GetPendingNotifications(db *gorm.DB, limit int) ([]PushNotification, error) {
	now := time.Now().UTC()
	var notifications []PushNotification
	err := db.Where("status = ? AND (scheduled_at IS NULL OR scheduled_at <= ?) AND (expires_at IS NULL OR expires_at > ?)", PushStatusPending, now, now).
		Order("priority DESC, created_at ASC").
		Limit(limit).
		Find(&notifications).Error
	return notifications, err
}

// MarkNotificationSent marks a notification as sent.
func MarkNotificationSent(db *gorm.DB, notificationID uint, providerMessageIDs []string, providerResponse map[string]any) error {
	now := time.Now().UTC()
	return db.Model(&PushNotification{}).
		Where("id = ?", notificationID).
		Updates(map[string]any{
			"status":               PushStatusSent,
			"sent_at":              now,
			"provider_message_ids": datatypes.NewJSONType(providerMessageIDs),
			"provider_response":    datatypes.NewJSONType(providerResponse),
		}).Error
}

// MarkNotificationDelivered marks a notification as delivered.
func MarkNotificationDelivered(db *gorm.DB, notificationID uint) error {
	now := time.Now().UTC()
	return db.Model(&PushNotification{}).
		Where("id = ?", notificationID).
		Updates(map[string]any{
			"status":       PushStatusDelivered,
			"delivered_at": now,
		}).Error
}

// MarkNotificationFailed marks a notification as failed.
func MarkNotificationFailed(db *gorm.DB, notificationID uint, reason string) error {
	now := time.Now().UTC()
	return db.Model(&PushNotification{}).
		Where("id = ?", notificationID).
		Updates(map[string]any{
			"status":        PushStatusFailed,
			"failed_at":     now,
			"failed_reason": reason,
		}).Error
}

// GetNotificationHistory returns paginated notification history for a customer.
func GetNotificationHistory(db *gorm.DB, customerID uint, page, limit int, status *PushNotificationStatus) ([]PushNotification, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := db.Where("customer_id = ?", customerID).Order("created_at DESC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&PushNotification{}).Count(&total)

	var notifications []PushNotification
	q.Limit(limit).Offset(offset).Find(&notifications)

	return notifications, total, nil
}

// ==================== NOTIFICATION TEMPLATES ====================

// NotificationTemplate represents a reusable notification template.
type NotificationTemplate struct {
	gorm.Model

	Name        string `json:"name" form:"name" gorm:"size:120;uniqueIndex;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	Title       string `json:"title" form:"title" gorm:"size:256;not null"`
	Body        string `json:"body" form:"body" gorm:"type:text;not null"`
	ImageURL    string `json:"image_url,omitempty" form:"image_url" gorm:"size:512"`
	IconURL     string `json:"icon_url,omitempty" form:"icon_url" gorm:"size:512"`
	Sound       string `json:"sound,omitempty" form:"sound" gorm:"size:64"`
	ClickAction string `json:"click_action,omitempty" form:"click_action" gorm:"size:256"`

	// Variables that can be replaced: {{customer_name}}, {{order_number}}, etc.
	Variables []string `json:"variables,omitempty" gorm:"type:jsonb"`

	IsActive bool   `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Category string `json:"category,omitempty" form:"category" gorm:"size:64;index"` // ORDER, PROMO, LOYALTY, SYSTEM, etc.
}

// GetTemplate returns a template by name.
func GetTemplate(db *gorm.DB, name string) (*NotificationTemplate, error) {
	var template NotificationTemplate
	err := db.Where("name = ? AND is_active = ?", name, true).First(&template).Error
	return &template, err
}

// RenderTemplate renders a template with variables.
func (t *NotificationTemplate) Render(variables map[string]string) (title, body string) {
	title = t.Title
	body = t.Body
	for key, value := range variables {
		placeholder := "{{" + key + "}}"
		title = replaceAll(title, placeholder, value)
		body = replaceAll(body, placeholder, value)
	}
	return title, body
}

func replaceAll(s, old, new string) string {
	for {
		newS := replaceOnce(s, old, new)
		if newS == s {
			break
		}
		s = newS
	}
	return s
}

func replaceOnce(s, old, new string) string {
	idx := -1
	for i := 0; i <= len(s)-len(old); i++ {
		if s[i:i+len(old)] == old {
			idx = i
			break
		}
	}
	if idx == -1 {
		return s
	}
	return s[:idx] + new + s[idx+len(old):]
}

// ==================== PREDEFINED TEMPLATES ====================

// DefaultNotificationTemplates returns the default notification templates.
func DefaultNotificationTemplates() []NotificationTemplate {
	return []NotificationTemplate{
		{
			Name:        "order_confirmed",
			Description: "Заказ подтвержден продавцом",
			Category:    "ORDER",
			Title:       "Заказ {{order_number}} подтвержден! ✅",
			Body:        "Продавец начал готовить ваш заказ. Ожидаемое время: {{estimated_time}}",
			Variables:   []string{"order_number", "estimated_time"},
			ClickAction: "app://orders/{{order_id}}",
			IsActive:    true,
		},
		{
			Name:        "order_ready_pickup",
			Description: "Заказ готов к самовывозу",
			Category:    "ORDER",
			Title:       "Заказ {{order_number}} готов! 📦",
			Body:        "Ваш заказ ждет вас в {{branch_name}}. Адрес: {{branch_address}}",
			Variables:   []string{"order_number", "branch_name", "branch_address"},
			ClickAction: "app://orders/{{order_id}}",
			IsActive:    true,
		},
		{
			Name:        "order_out_for_delivery",
			Description: "Заказ передан курьеру",
			Category:    "ORDER",
			Title:       "Курьер в пути! 🚚",
			Body:        "Курьер {{courier_name}} забрал заказ {{order_number}}. Ожидаемое прибытие: {{eta}}",
			Variables:   []string{"order_number", "courier_name", "eta"},
			ClickAction: "app://tracking/{{order_id}}",
			IsActive:    true,
		},
		{
			Name:        "order_delivered",
			Description: "Заказ доставлен",
			Category:    "ORDER",
			Title:       "Заказ {{order_number}} доставлен! 🎉",
			Body:        "Приятного аппетита! Оцените качество доставки.",
			Variables:   []string{"order_number"},
			ClickAction: "app://orders/{{order_id}}/rate",
			IsActive:    true,
		},
		{
			Name:        "order_cancelled",
			Description: "Заказ отменен",
			Category:    "ORDER",
			Title:       "Заказ {{order_number}} отменен ❌",
			Body:        "Причина: {{reason}}. Мы вернем деньги в течение 3-5 дней.",
			Variables:   []string{"order_number", "reason"},
			ClickAction: "app://orders/{{order_id}}",
			IsActive:    true,
		},
		{
			Name:        "promo_expiring",
			Description: "Промокод скоро истечет",
			Category:    "PROMO",
			Title:       "Не упустите скидку! ⏰",
			Body:        "Ваш промокод {{promo_code}} действует до {{expiry_date}}. Воспользуйтесь сейчас!",
			Variables:   []string{"promo_code", "expiry_date"},
			ClickAction: "app://cart",
			IsActive:    true,
		},
		{
			Name:        "loyalty_tier_upgrade",
			Description: "Повышение тира лояльности",
			Category:    "LOYALTY",
			Title:       "Поздравляем! Вы достигли тир {{new_tier}}! 🏆",
			Body:        "Теперь ваш кэшбэк: {{cashback}}%. Новые привилегии доступны.",
			Variables:   []string{"new_tier", "cashback"},
			ClickAction: "app://loyalty",
			IsActive:    true,
		},
		{
			Name:        "referral_reward",
			Description: "Награда за реферала",
			Category:    "REFERRAL",
			Title:       "Вы получили награду за друга! 🎁",
			Body:        "{{friend_name}} сделал первый заказ. Начислено: {{points}} баллов + {{amount}} TMT.",
			Variables:   []string{"friend_name", "points", "amount"},
			ClickAction: "app://referral",
			IsActive:    true,
		},
		{
			Name:        "wallet_topup_success",
			Description: "Успешное пополнение кошелька",
			Category:    "WALLET",
			Title:       "Кошелек пополнен! 💰",
			Body:        "На счет зачислено {{amount}} {{currency}}. Текущий баланс: {{balance}}.",
			Variables:   []string{"amount", "currency", "balance"},
			ClickAction: "app://wallet",
			IsActive:    true,
		},
		{
			Name:        "points_expiring",
			Description: "Баллы лояльности сгорят",
			Category:    "LOYALTY",
			Title:       "Ваши баллы сгорят скоро! 🔥",
			Body:        "{{points}} баллов сгорят {{expiry_date}}. Обменяйте на скидку или подарок.",
			Variables:   []string{"points", "expiry_date"},
			ClickAction: "app://loyalty/redeem",
			IsActive:    true,
		},
		{
			Name:        "new_recommendations",
			Description: "Новые рекомендации товаров",
			Category:    "RECOMMENDATION",
			Title:       "Мы подобрали для вас! 🎯",
			Body:        "Новые товары по вашим интересам: {{category}}. Посмотрите каталог.",
			Variables:   []string{"category"},
			ClickAction: "app://catalog",
			IsActive:    true,
		},
		{
			Name:        "price_drop",
			Description: "Снижение цены на избранное",
			Category:    "PRICE_ALERT",
			Title:       "Цена снизилась! 📉",
			Body:        "{{product_name}} теперь стоит {{new_price}} (было {{old_price}}). Быстрее закажите!",
			Variables:   []string{"product_name", "new_price", "old_price"},
			ClickAction: "app://product/{{product_id}}",
			IsActive:    true,
		},
	}
}
