package orders

import (
	"time"

	"caravan/shared/pkg/utils"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// GiftCardStatus represents the status of a gift card.
type GiftCardStatus string

const (
	GiftCardStatusActive    GiftCardStatus = "ACTIVE"
	GiftCardStatusRedeemed  GiftCardStatus = "REDEEMED"
	GiftCardStatusExpired   GiftCardStatus = "EXPIRED"
	GiftCardStatusCancelled GiftCardStatus = "CANCELLED"
	GiftCardStatusPending   GiftCardStatus = "PENDING" // Pending payment
)

// GiftCardType represents the type of gift card.
type GiftCardType string

const (
	GiftCardTypeDigital  GiftCardType = "DIGITAL"  // E-gift card (email/SMS)
	GiftCardTypePhysical GiftCardType = "PHYSICAL" // Physical card
	GiftCardTypePromo    GiftCardType = "PROMO"    // Promotional gift card
)

// GiftCard represents a gift card.
type GiftCard struct {
	gorm.Model

	Code  string `json:"code" form:"code" gorm:"size:32;uniqueIndex;not null"`   // Human-readable code (e.g., GC-ABCD-1234)
	Token string `json:"token" form:"token" gorm:"size:64;uniqueIndex;not null"` // Secure token for redemption

	// Purchaser
	PurchaserID *uint `json:"purchaser_id,omitempty" form:"purchaser_id" gorm:"index"` // Null for promo cards

	// Recipient
	RecipientEmail string `json:"recipient_email,omitempty" form:"recipient_email" gorm:"size:120;index"`
	RecipientPhone string `json:"recipient_phone,omitempty" form:"recipient_phone" gorm:"size:32;index"`
	RecipientName  string `json:"recipient_name,omitempty" form:"recipient_name" gorm:"size:120"`
	Message        string `json:"message,omitempty" form:"message" gorm:"size:500"` // Personal message

	// Details
	Type       GiftCardType `json:"type" form:"type" gorm:"size:32;default:'DIGITAL'"`
	DesignID   *uint        `json:"design_id,omitempty" form:"design_id" gorm:"index"` // Card design template
	DesignName string       `json:"design_name,omitempty" form:"design_name" gorm:"size:120"`

	// Value
	InitialAmount  float64 `json:"initial_amount" form:"initial_amount" gorm:"type:decimal(14,2);not null"`
	CurrentBalance float64 `json:"current_balance" form:"current_balance" gorm:"type:decimal(14,2);default:0"`
	CurrencyCode   string  `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`

	// Status
	Status GiftCardStatus `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index"`

	// Validity
	ExpiresAt   *time.Time `json:"expires_at,omitempty" form:"expires_at" gorm:"index"` // Null = no expiry
	ActivatedAt *time.Time `json:"activated_at,omitempty" gorm:"index"`

	// Redemption
	RedeemedAt      *time.Time `json:"redeemed_at,omitempty" gorm:"index"`
	RedeemedBy      *uint      `json:"redeemed_by,omitempty" form:"redeemed_by" gorm:"index"` // Customer who redeemed
	RedeemedOrderID *uint      `json:"redeemed_order_id,omitempty" form:"redeemed_order_id" gorm:"index"`

	// Delivery (for physical cards)
	DeliveryAddressID *uint  `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	TrackingNumber    string `json:"tracking_number,omitempty" form:"tracking_number" gorm:"size:120"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (g *GiftCard) BeforeCreate(tx *gorm.DB) error {
	if g.Code == "" {
		g.Code = "GC-" + uuid.New().String()[:8]
	}
	if g.Token == "" {
		g.Token = uuid.New().String()
	}
	if g.Status == "" {
		g.Status = GiftCardStatusActive
	}
	if g.CurrentBalance == 0 {
		g.CurrentBalance = g.InitialAmount
	}
	return nil
}

// IsValid checks if the gift card can be used.
func (g *GiftCard) IsValid(now time.Time) bool {
	if g.Status != GiftCardStatusActive {
		return false
	}
	if g.ExpiresAt != nil && now.After(*g.ExpiresAt) {
		return false
	}
	if g.CurrentBalance <= 0 {
		return false
	}
	return true
}

// Redeem redeems the gift card for an order.
func (g *GiftCard) Redeem(db *gorm.DB, customerID, orderID uint, amount float64) error {
	if !g.IsValid(time.Now().UTC()) {
		return gorm.ErrInvalidData
	}
	if amount > g.CurrentBalance {
		return gorm.ErrInvalidData // Insufficient balance
	}

	g.CurrentBalance -= amount
	if g.CurrentBalance <= 0 {
		g.Status = GiftCardStatusRedeemed
		g.RedeemedAt = utils.PtrTime(time.Now().UTC())
		g.RedeemedBy = &customerID
		g.RedeemedOrderID = &orderID
	}

	// Record transaction
	tx := GiftCardTransaction{
		GiftCardID:    g.ID,
		Type:          GiftCardTransactionTypeRedeem,
		Amount:        -amount,
		BalanceAfter:  g.CurrentBalance,
		ReferenceID:   &orderID,
		ReferenceType: "ORDER",
		Description:   "Redeemed for order #" + string(rune(orderID)),
		ProcessedAt:   utils.PtrTime(time.Now().UTC()),
	}
	db.Create(&tx)

	return db.Save(g).Error
}

// Topup adds balance to a reloadable gift card.
func (g *GiftCard) Topup(db *gorm.DB, amount float64, referenceID *uint, referenceType, description string) error {
	if g.Status != GiftCardStatusActive {
		return gorm.ErrInvalidData
	}

	g.CurrentBalance += amount

	tx := GiftCardTransaction{
		GiftCardID:    g.ID,
		Type:          GiftCardTransactionTypeTopup,
		Amount:        amount,
		BalanceAfter:  g.CurrentBalance,
		ReferenceID:   referenceID,
		ReferenceType: referenceType,
		Description:   description,
		ProcessedAt:   utils.PtrTime(time.Now().UTC()),
	}
	db.Create(&tx)

	return db.Save(g).Error
}

// GiftCardTransactionType represents the type of gift card transaction.
type GiftCardTransactionType string

const (
	GiftCardTransactionTypePurchase  GiftCardTransactionType = "PURCHASE"
	GiftCardTransactionTypeTopup     GiftCardTransactionType = "TOPUP"
	GiftCardTransactionTypeRedeem    GiftCardTransactionType = "REDEEM"
	GiftCardTransactionTypeRefund    GiftCardTransactionType = "REFUND"
	GiftCardTransactionTypeExpired   GiftCardTransactionType = "EXPIRED"
	GiftCardTransactionTypeCancelled GiftCardTransactionType = "CANCELLED"
	GiftCardTransactionTypeTransfer  GiftCardTransactionType = "TRANSFER"
)

// GiftCardTransaction represents a transaction on a gift card.
type GiftCardTransaction struct {
	gorm.Model

	GiftCardID uint `json:"gift_card_id" form:"gift_card_id" gorm:"index;not null"`

	Type         GiftCardTransactionType `json:"type" form:"type" gorm:"size:32;index;not null"`
	Amount       float64                 `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"` // Positive for credit, negative for debit
	BalanceAfter float64                 `json:"balance_after" form:"balance_after" gorm:"type:decimal(14,2);not null"`

	ReferenceID   *uint  `json:"reference_id,omitempty" form:"reference_id" gorm:"index"`
	ReferenceType string `json:"reference_type,omitempty" form:"reference_type" gorm:"size:32"` // ORDER, PAYMENT, etc.

	Description string     `json:"description,omitempty" form:"description" gorm:"size:500"`
	ProcessedAt *time.Time `json:"processed_at,omitempty" gorm:"index"`

	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// GiftCardDesign represents a gift card design template.
type GiftCardDesign struct {
	gorm.Model

	Name        string `json:"name" form:"name" gorm:"size:120;uniqueIndex;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`
	Category    string `json:"category,omitempty" form:"category" gorm:"size:64;index"` // BIRTHDAY, HOLIDAY, THANK_YOU, GENERIC, etc.

	// Visual
	ImageURL     string `json:"image_url" form:"image_url" gorm:"size:500;not null"` // Front design
	BackImageURL string `json:"back_image_url,omitempty" form:"back_image_url" gorm:"size:500"`
	ThumbnailURL string `json:"thumbnail_url,omitempty" form:"thumbnail_url" gorm:"size:500"`

	// Customization areas
	CustomizableFields []string `json:"customizable_fields,omitempty" gorm:"type:jsonb"` // message, recipient_name, amount

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsPremium bool `json:"is_premium" form:"is_premium" gorm:"default:false"` // Requires premium subscription
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// CreateGiftCard creates a new gift card (purchase).
func CreateGiftCard(db *gorm.DB, purchaserID *uint, req CreateGiftCardRequest) (*GiftCard, error) {
	if req.Amount <= 0 {
		return nil, gorm.ErrInvalidData
	}

	card := &GiftCard{
		PurchaserID:       purchaserID,
		RecipientEmail:    req.RecipientEmail,
		RecipientPhone:    req.RecipientPhone,
		RecipientName:     req.RecipientName,
		Message:           req.Message,
		Type:              req.Type,
		DesignID:          req.DesignID,
		InitialAmount:     req.Amount,
		CurrentBalance:    req.Amount,
		CurrencyCode:      req.CurrencyCode,
		ExpiresAt:         req.ExpiresAt,
		DeliveryAddressID: req.DeliveryAddressID,
		Status:            GiftCardStatusActive,
	}

	if req.DeliveryAddressID != nil {
		card.Type = GiftCardTypePhysical
	}

	if err := db.Create(card).Error; err != nil {
		return nil, err
	}

	// Record purchase transaction
	if purchaserID != nil {
		tx := GiftCardTransaction{
			GiftCardID:    card.ID,
			Type:          GiftCardTransactionTypePurchase,
			Amount:        req.Amount,
			BalanceAfter:  req.Amount,
			ReferenceID:   purchaserID,
			ReferenceType: "PURCHASE",
			Description:   "Gift card purchase",
			ProcessedAt:   utils.PtrTime(time.Now().UTC()),
		}
		db.Create(&tx)
	}

	// TODO: Send notification to recipient (email/SMS)

	return card, nil
}

type CreateGiftCardRequest struct {
	RecipientEmail    string
	RecipientPhone    string
	RecipientName     string
	Message           string
	Type              GiftCardType
	DesignID          *uint
	Amount            float64
	CurrencyCode      string
	ExpiresAt         *time.Time
	DeliveryAddressID *uint
}

// GetGiftCardByToken retrieves a gift card by its secure token.
func GetGiftCardByToken(db *gorm.DB, token string) (*GiftCard, error) {
	var card GiftCard
	err := db.Where("token = ?", token).First(&card).Error
	return &card, err
}

// GetGiftCardByCode retrieves a gift card by its human-readable code.
func GetGiftCardByCode(db *gorm.DB, code string) (*GiftCard, error) {
	var card GiftCard
	err := db.Where("code = ?", code).First(&card).Error
	return &card, err
}

// GetCustomerGiftCards retrieves gift cards for a customer (purchased or received).
func GetCustomerGiftCards(db *gorm.DB, customerID uint, status *GiftCardStatus, page, limit int) ([]GiftCard, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := db.Where("purchaser_id = ? OR (recipient_email IN (SELECT email FROM customers WHERE id = ?) OR recipient_phone IN (SELECT phone FROM customers WHERE id = ?))", customerID, customerID, customerID).
		Order("created_at DESC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&GiftCard{}).Count(&total)

	var cards []GiftCard
	q.Limit(limit).Offset(offset).Find(&cards)

	return cards, total, nil
}

// GiftCardTransactionResponse represents a transaction in API response.
type GiftCardTransactionResponse struct {
	ID            uint       `json:"id"`
	Type          string     `json:"type"`
	Amount        float64    `json:"amount"`
	BalanceAfter  float64    `json:"balance_after"`
	ReferenceID   *uint      `json:"reference_id,omitempty"`
	ReferenceType string     `json:"reference_type,omitempty"`
	Description   string     `json:"description,omitempty"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
}

// GetGiftCardTransactions retrieves transactions for a gift card.
func GetGiftCardTransactions(db *gorm.DB, giftCardID, customerID uint, page, limit int) ([]GiftCardTransaction, int64, error) {
	// Verify ownership
	var card GiftCard
	if err := db.Where("id = ? AND (purchaser_id = ? OR redeemed_by = ?)", giftCardID, customerID, customerID).First(&card).Error; err != nil {
		return nil, 0, err
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var total int64
	db.Model(&GiftCardTransaction{}).Where("gift_card_id = ?", giftCardID).Count(&total)

	var transactions []GiftCardTransaction
	db.Where("gift_card_id = ?", giftCardID).Order("created_at DESC").Limit(limit).Offset(offset).Find(&transactions)

	return transactions, total, nil
}

// GiftCardBalanceResponse represents a gift card balance response.
type GiftCardBalanceResponse struct {
	Code           string     `json:"code"`
	Token          string     `json:"token"`
	InitialAmount  float64    `json:"initial_amount"`
	CurrentBalance float64    `json:"current_balance"`
	CurrencyCode   string     `json:"currency_code"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	DesignName     string     `json:"design_name,omitempty"`
	DesignImageURL string     `json:"design_image_url,omitempty"`
}

// CheckGiftCardBalance checks the balance of a gift card (public endpoint).
func CheckGiftCardBalance(db *gorm.DB, codeOrToken string) (*GiftCardBalanceResponse, error) {
	var card GiftCard
	err := db.Where("code = ? OR token = ?", codeOrToken, codeOrToken).First(&card).Error
	if err != nil {
		return nil, err
	}

	var design GiftCardDesign
	db.First(&design, card.DesignID)

	return &GiftCardBalanceResponse{
		Code:           card.Code,
		Token:          card.Token,
		InitialAmount:  card.InitialAmount,
		CurrentBalance: card.CurrentBalance,
		CurrencyCode:   card.CurrencyCode,
		Status:         string(card.Status),
		ExpiresAt:      card.ExpiresAt,
		DesignName:     design.Name,
		DesignImageURL: design.ImageURL,
	}, nil
}

// GiftCardService provides business logic for gift cards.
type GiftCardService struct {
	db *gorm.DB
}

func NewGiftCardService(db *gorm.DB) *GiftCardService {
	return &GiftCardService{db: db}
}

func (s *GiftCardService) PurchaseGiftCard(purchaserID *uint, req CreateGiftCardRequest) (*GiftCard, error) {
	return CreateGiftCard(s.db, purchaserID, req)
}

func (s *GiftCardService) RedeemGiftCard(token string, customerID, orderID uint, amount float64) error {
	card, err := GetGiftCardByToken(s.db, token)
	if err != nil {
		return err
	}
	return card.Redeem(s.db, customerID, orderID, amount)
}

func (s *GiftCardService) GetBalance(codeOrToken string) (*GiftCardBalanceResponse, error) {
	return CheckGiftCardBalance(s.db, codeOrToken)
}

func (s *GiftCardService) GetGiftCardHistory(customerID uint, page, limit int) ([]GiftCard, int64, error) {
	return GetCustomerGiftCards(s.db, customerID, nil, page, limit)
}

func (s *GiftCardService) GetDesigns(category string, activeOnly bool) ([]GiftCardDesign, error) {
	q := s.db.Model(&GiftCardDesign{}).Order("sort_order ASC, name ASC")
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	if category != "" {
		q = q.Where("category = ?", category)
	}
	var designs []GiftCardDesign
	q.Find(&designs)
	return designs, nil
}

func (s *GiftCardService) ExpireOldCards() error {
	now := time.Now().UTC()
	return s.db.Model(&GiftCard{}).
		Where("status = ? AND expires_at IS NOT NULL AND expires_at < ?", GiftCardStatusActive, now).
		Updates(map[string]any{
			"status": GiftCardStatusExpired,
		}).Error
}
