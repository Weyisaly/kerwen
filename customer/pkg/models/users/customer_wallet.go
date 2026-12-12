package users

import (
	"caravan/pkg/models/location"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// CustomerWallet represents a customer's wallet with balance and currency.
type CustomerWallet struct {
	gorm.Model

	CustomerID   uint                 `json:"customer_id" form:"customer_id" gorm:"uniqueIndex;not null"`
	Customer     *Customer            `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Balance      float64              `json:"balance" form:"balance" gorm:"type:decimal(14,2);default:0"`
	CurrencyCode string               `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`
	Currency     *location.Currency   `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	FrozenBalance float64             `json:"frozen_balance" form:"frozen_balance" gorm:"type:decimal(14,2);default:0"` // Reserved for pending orders

	Metadata     datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	Transactions []WalletTransaction `json:"-" gorm:"foreignKey:WalletID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (w *CustomerWallet) BeforeCreate(tx *gorm.DB) error {
	if w.CurrencyCode == "" {
		w.CurrencyCode = "TMT"
	}
	return nil
}

// WalletTransactionType represents the type of wallet transaction.
type WalletTransactionType string

const (
	WalletTransactionTypeTopup           WalletTransactionType = "TOPUP"            // Пополнение
	WalletTransactionTypePayment         WalletTransactionType = "PAYMENT"          // Оплата заказа
	WalletTransactionTypeRefund          WalletTransactionType = "REFUND"           // Возврат средств
	WalletTransactionTypeCashback        WalletTransactionType = "CASHBACK"         // Кэшбэк
	WalletTransactionTypeReferralBonus   WalletTransactionType = "REFERRAL_BONUS"   // Реферальный бонус
	WalletTransactionTypePromoBonus      WalletTransactionType = "PROMO_BONUS"      // Промо бонус
	WalletTransactionTypeLoyaltyRedeem   WalletTransactionType = "LOYALTY_REDEEM"   // Списание баллов лояльности
	WalletTransactionTypeAdjustment      WalletTransactionType = "ADJUSTMENT"       // Корректировка (админ)
	WalletTransactionTypePayout          WalletTransactionType = "PAYOUT"           // Вывод средств
	WalletTransactionTypeFrozen          WalletTransactionType = "FROZEN"           // Заморозка (резерв под заказ)
	WalletTransactionTypeUnfrozen        WalletTransactionType = "UNFROZEN"         // Разморозка
)

// WalletTransactionStatus represents the status of a wallet transaction.
type WalletTransactionStatus string

const (
	WalletTransactionStatusPending   WalletTransactionStatus = "PENDING"
	WalletTransactionStatusCompleted WalletTransactionStatus = "COMPLETED"
	WalletTransactionStatusFailed    WalletTransactionStatus = "FAILED"
	WalletTransactionStatusCancelled WalletTransactionStatus = "CANCELLED"
)

// WalletTransaction represents a single wallet transaction.
type WalletTransaction struct {
	gorm.Model

	WalletID       uint                      `json:"wallet_id" form:"wallet_id" gorm:"index;not null"`
	Wallet         *CustomerWallet           `json:"wallet,omitempty" gorm:"foreignKey:WalletID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Type           WalletTransactionType     `json:"type" form:"type" gorm:"size:32;index;not null"`
	Status         WalletTransactionStatus   `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"`

	Amount         float64                   `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"` // Positive for credit, negative for debit
	BalanceAfter   float64                   `json:"balance_after" form:"balance_after" gorm:"type:decimal(14,2);not null"`

	ReferenceID    *uint                     `json:"reference_id,omitempty" form:"reference_id" gorm:"index"`
	ReferenceType  string                    `json:"reference_type,omitempty" form:"reference_type" gorm:"size:32"` // ORDER, REFERRAL, PROMO, ADJUSTMENT, etc.

	Description    string                    `json:"description,omitempty" form:"description" gorm:"size:500"`
	Metadata       datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"` // External IDs, gateway response, etc.

	ProcessedAt    *time.Time                `json:"processed_at,omitempty" gorm:"index"`
	FailedReason   string                    `json:"failed_reason,omitempty" form:"failed_reason" gorm:"size:500"`
}

// GetOrCreateWallet retrieves the customer's wallet or creates a new one.
func GetOrCreateWallet(db *gorm.DB, customerID uint) (*CustomerWallet, error) {
	var wallet CustomerWallet
	err := db.Where("customer_id = ?", customerID).First(&wallet).Error
	if err == nil {
		return &wallet, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	wallet = CustomerWallet{
		CustomerID:   customerID,
		CurrencyCode: "TMT",
		Balance:      0,
		FrozenBalance: 0,
	}
	if err := db.Create(&wallet).Error; err != nil {
		return nil, err
	}
	return &wallet, nil
}

// Credit adds funds to the wallet (positive amount).
func (w *CustomerWallet) Credit(db *gorm.DB, amount float64, txType WalletTransactionType, refID *uint, refType, desc string, metadata map[string]any) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}

	return w.addTransaction(db, amount, txType, refID, refType, desc, metadata)
}

// Debit subtracts funds from the wallet (positive amount, stored as negative).
func (w *CustomerWallet) Debit(db *gorm.DB, amount float64, txType WalletTransactionType, refID *uint, refType, desc string, metadata map[string]any) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}
	if w.Balance < amount {
		return nil, gorm.ErrInvalidData // Insufficient funds
	}

	return w.addTransaction(db, -amount, txType, refID, refType, desc, metadata)
}

// Freeze reserves funds for a pending order.
func (w *CustomerWallet) Freeze(db *gorm.DB, amount float64, orderID uint) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}
	if w.Balance < amount {
		return nil, gorm.ErrInvalidData // Insufficient funds
	}

	w.Balance -= amount
	w.FrozenBalance += amount
	if err := db.Save(w).Error; err != nil {
		return nil, err
	}

	refType := "ORDER"
	desc := "Funds frozen for order"
	metadata := map[string]any{"order_id": orderID}

	tx := &WalletTransaction{
		WalletID:      w.ID,
		Type:          WalletTransactionTypeFrozen,
		Status:        WalletTransactionStatusCompleted,
		Amount:        -amount,
		BalanceAfter:  w.Balance,
		ReferenceID:   &orderID,
		ReferenceType: refType,
		Description:   desc,
		ProcessedAt:   ptrTime(time.Now().UTC()),
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	db.Create(tx)
	return tx, nil
}

// Unfreeze releases frozen funds (e.g., order cancelled).
func (w *CustomerWallet) Unfreeze(db *gorm.DB, amount float64, orderID uint) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}
	if w.FrozenBalance < amount {
		amount = w.FrozenBalance // Can't unfreeze more than frozen
	}

	w.FrozenBalance -= amount
	w.Balance += amount
	if err := db.Save(w).Error; err != nil {
		return nil, err
	}

	refType := "ORDER"
	desc := "Funds unfrozen for order"
	metadata := map[string]any{"order_id": orderID}

	tx := &WalletTransaction{
		WalletID:      w.ID,
		Type:          WalletTransactionTypeUnfrozen,
		Status:        WalletTransactionStatusCompleted,
		Amount:        amount,
		BalanceAfter:  w.Balance,
		ReferenceID:   &orderID,
		ReferenceType: refType,
		Description:   desc,
		ProcessedAt:   ptrTime(time.Now().UTC()),
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	db.Create(tx)
	return tx, nil
}

// Capture converts frozen funds to completed payment (order confirmed).
func (w *CustomerWallet) Capture(db *gorm.DB, amount float64, orderID uint) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}
	if w.FrozenBalance < amount {
		return nil, gorm.ErrInvalidData
	}

	w.FrozenBalance -= amount
	// Balance already reduced at freeze time, no change needed
	if err := db.Save(w).Error; err != nil {
		return nil, err
	}

	refType := "ORDER"
	desc := "Payment captured for order"
	metadata := map[string]any{"order_id": orderID}

	tx := &WalletTransaction{
		WalletID:      w.ID,
		Type:          WalletTransactionTypePayment,
		Status:        WalletTransactionStatusCompleted,
		Amount:        0, // No net balance change, already frozen
		BalanceAfter:  w.Balance,
		ReferenceID:   &orderID,
		ReferenceType: refType,
		Description:   desc,
		ProcessedAt:   ptrTime(time.Now().UTC()),
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	db.Create(tx)
	return tx, nil
}

// Refund returns funds to wallet (e.g., order refunded).
func (w *CustomerWallet) Refund(db *gorm.DB, amount float64, orderID uint, reason string) (*WalletTransaction, error) {
	if amount <= 0 {
		return nil, gorm.ErrInvalidData
	}

	w.Balance += amount
	if err := db.Save(w).Error; err != nil {
		return nil, err
	}

	refType := "ORDER"
	desc := "Refund for order: " + reason
	metadata := map[string]any{"order_id": orderID, "reason": reason}

	return w.addTransaction(db, amount, WalletTransactionTypeRefund, &orderID, refType, desc, metadata)
}

// addTransaction is the internal method to create a transaction record.
func (w *CustomerWallet) addTransaction(db *gorm.DB, amount float64, txType WalletTransactionType, refID *uint, refType, desc string, metadata map[string]any) (*WalletTransaction, error) {
	w.Balance += amount
	if err := db.Save(w).Error; err != nil {
		return nil, err
	}

	tx := &WalletTransaction{
		WalletID:      w.ID,
		Type:          txType,
		Status:        WalletTransactionStatusCompleted,
		Amount:        amount,
		BalanceAfter:  w.Balance,
		ReferenceID:   refID,
		ReferenceType: refType,
		Description:   desc,
		ProcessedAt:   ptrTime(time.Now().UTC()),
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	if err := db.Create(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

// GetTransactions returns paginated transaction history.
func GetTransactions(db *gorm.DB, walletID uint, page, limit int, txType *WalletTransactionType) ([]WalletTransaction, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := db.Where("wallet_id = ?", walletID).
		Order("created_at DESC")

	if txType != nil {
		q = q.Where("type = ?", *txType)
	}

	var total int64
	if err := q.Model(&WalletTransaction{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var transactions []WalletTransaction
	if err := q.Limit(limit).Offset(offset).Find(&transactions).Error; err != nil {
		return nil, 0, err
	}

	return transactions, total, nil
}

// ptrTime returns a pointer to the given time.
func ptrTime(t time.Time) *time.Time {
	return &t
}