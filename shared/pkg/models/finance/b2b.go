package finance

import (
	"caravan/shared/pkg/models/users"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// B2BCreditAgreement defines wholesale credit terms between a supplier and a buyer business.
type B2BCreditAgreement struct {
	gorm.Model
	Code               string                 `json:"code" gorm:"size:36;uniqueIndex;not null"`
	SupplierBusinessID uint                   `json:"supplier_business_id" gorm:"index;not null"`
	SupplierBusiness   *users.BusinessAccount `json:"supplier_business,omitempty" gorm:"foreignKey:SupplierBusinessID;references:ID"`
	BuyerBusinessID    uint                   `json:"buyer_business_id" gorm:"index;not null"`
	BuyerBusiness      *users.BusinessAccount `json:"buyer_business,omitempty" gorm:"foreignKey:BuyerBusinessID;references:ID"`
	CreditLimit        float64                `json:"credit_limit" gorm:"type:decimal(16,2);default:0.00"`
	UsedCredit         float64                `json:"used_credit" gorm:"type:decimal(16,2);default:0.00"`
	Currency           string                 `json:"currency" gorm:"size:8;default:'TMT'"`
	TermDays           int                    `json:"term_days" gorm:"default:30"`
	IsActive           bool                   `json:"is_active" gorm:"default:true"`
	Status             string                 `json:"status" gorm:"size:24;default:'ACTIVE';index"` // ACTIVE, SUSPENDED, REVOKED
	Notes              string                 `json:"notes,omitempty" gorm:"size:500"`
}

func (a *B2BCreditAgreement) BeforeCreate(tx *gorm.DB) error {
	if a.Code == "" {
		a.Code = uuid.New().String()
	}
	if a.Status == "" {
		a.Status = "ACTIVE"
	}
	return nil
}
