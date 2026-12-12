package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var validBusinessStatuses = map[users.BusinessStatus]bool{
	users.BusinessStatusPendingApproval: true,
	users.BusinessStatusActive:          true,
	users.BusinessStatusSuspended:       true,
	users.BusinessStatusBlocked:         true,
	users.BusinessStatusInactive:        true,
	users.BusinessStatusPendingPayment:  true,
	users.BusinessStatusRejected:        true,
}

type createBusinessAccountRequest struct {
	Login                 string         `json:"login" binding:"required"`
	Password              string         `json:"password" binding:"required"`
	Name                  string         `json:"name" binding:"required"`
	Description           string         `json:"description"`
	Logo                  string         `json:"logo"`
	Banner                string         `json:"banner"`
	PrimaryPhoneNumber    string         `json:"primary_phone_number"`
	PhoneNumber           []string       `json:"phone_number"`
	Email                 string         `json:"email"`
	Address               string         `json:"address"`
	BusinessCategoryID    *uint          `json:"business_category_id"`
	BusinessTypeID        *uint          `json:"business_type_id"`
	CategoryIDs           []uint         `json:"category_ids"`
	CountryID             *uint          `json:"country_id"`
	StateID               *uint          `json:"state_id"`
	CityID                *uint          `json:"city_id"`
	DistrictID            *uint          `json:"district_id"`
	LocationID            *uint          `json:"location_id"`
	Latitude              float64        `json:"latitude"`
	Longitude             float64        `json:"longitude"`
	Status                string         `json:"status"`
	IsVerified            *bool          `json:"is_verified"`
	Delivery              *bool          `json:"delivery_agent"`
	IsOpen                *bool          `json:"is_open"`
	IsBusy                *bool          `json:"is_busy"`
	ExpireDate            *time.Time     `json:"expire_date"`
	MembershipID          *uint          `json:"membership_id"`
	WorkingHours          map[string]any `json:"working_hours"`
	B2B                   *bool          `json:"b2b"`
	B2BCreditLimit        float64        `json:"b2b_credit_limit"`
	B2BAvailableCredit    float64        `json:"b2b_available_credit"`
	B2BMaxCreditTermDays  *int           `json:"b2b_max_credit_term_days"`
	B2BMinOrderAmount     float64        `json:"b2b_min_order_amount"`
	IsLogistics           *bool          `json:"is_logistics"`
	LogisticsAvailable    *bool          `json:"logistics_available"`
	LogisticsFleetSize    int            `json:"logistics_fleet_size"`
	PreferredLogisticsIDs []uint         `json:"preferred_logistics_ids"`
}

// CreateBusinessAccount creates a new BusinessAccount with hashed password, taxonomy, geo, B2B, and logistics settings.
func CreateBusinessAccount(c *gin.Context) {
	var req createBusinessAccountRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login, password, and name are required"})
		return
	}

	login := strings.TrimSpace(req.Login)
	name := strings.TrimSpace(req.Name)
	if login == "" || name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login and name cannot be empty"})
		return
	}
	if len(req.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}

	var existingCount int64
	if err := database.DB.Model(&users.BusinessAccount{}).Where("LOWER(TRIM(login)) = LOWER(?)", login).Count(&existingCount).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	if existingCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "login is already in use"})
		return
	}

	status := users.BusinessStatusPendingApproval
	if s := strings.ToUpper(strings.TrimSpace(req.Status)); s != "" {
		st := users.BusinessStatus(s)
		if !validBusinessStatuses[st] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid business status"})
			return
		}
		status = st
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	biz := users.BusinessAccount{
		Login:                 login,
		Password:              hash,
		UserRole:              "business",
		Name:                  name,
		Description:           strings.TrimSpace(req.Description),
		Logo:                  strings.TrimSpace(req.Logo),
		Banner:                strings.TrimSpace(req.Banner),
		PrimaryPhoneNumber:    strings.TrimSpace(req.PrimaryPhoneNumber),
		PhoneNumber:           datatypes.NewJSONType(req.PhoneNumber),
		Email:                 strings.TrimSpace(req.Email),
		Address:               strings.TrimSpace(req.Address),
		BusinessCategoryID:    req.BusinessCategoryID,
		BusinessTypeID:        req.BusinessTypeID,
		CountryID:             req.CountryID,
		StateID:               req.StateID,
		CityID:                req.CityID,
		DistrictID:            req.DistrictID,
		LocationID:            req.LocationID,
		Latitude:              req.Latitude,
		Longitude:             req.Longitude,
		Status:                status,
		MembershipID:          req.MembershipID,
		WorkingHours:          datatypes.NewJSONType(req.WorkingHours),
		B2BCreditLimit:        req.B2BCreditLimit,
		B2BAvailableCredit:    req.B2BAvailableCredit,
		B2BMinOrderAmount:     req.B2BMinOrderAmount,
		LogisticsFleetSize:    req.LogisticsFleetSize,
		PreferredLogisticsIDs: datatypes.NewJSONType(req.PreferredLogisticsIDs),
		IsOpen:                true,
		LogisticsAvailable:    true,
		B2BMaxCreditTermDays:  30,
	}

	if req.IsVerified != nil {
		biz.IsVerified = *req.IsVerified
	}
	if req.Delivery != nil {
		biz.Delivery = *req.Delivery
	}
	if req.IsOpen != nil {
		biz.IsOpen = *req.IsOpen
	}
	if req.IsBusy != nil {
		biz.IsBusy = *req.IsBusy
	}
	if req.ExpireDate != nil {
		biz.ExpireDate = *req.ExpireDate
	}
	if req.B2B != nil {
		biz.B2B = *req.B2B
	}
	if req.B2BMaxCreditTermDays != nil {
		biz.B2BMaxCreditTermDays = *req.B2BMaxCreditTermDays
	}
	if req.IsLogistics != nil {
		biz.IsLogistics = *req.IsLogistics
	}
	if req.LogisticsAvailable != nil {
		biz.LogisticsAvailable = *req.LogisticsAvailable
	}

	if err := uploadImageField(c, &biz.Logo, "businesses/logos", "logo_file", "logo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid logo image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &biz.Banner, "businesses/banners", "banner_file", "banner"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid banner image: " + err.Error()})
		return
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&biz).Error; err != nil {
			return err
		}
		if len(req.CategoryIDs) > 0 {
			var cats []users.BusinessCategory
			if err := tx.Where("id IN ?", req.CategoryIDs).Find(&cats).Error; err != nil {
				return err
			}
			if len(cats) > 0 {
				if err := tx.Model(&biz).Association("Categories").Replace(cats); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = preloadBusinessAccount(database.DB).First(&biz, biz.ID).Error
	c.JSON(http.StatusCreated, gin.H{"data": biz})
}

// ListBusinessAccounts returns a paginated list of BusinessAccount records with advanced filtering and sorting.
func ListBusinessAccounts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	q := database.DB.Model(&users.BusinessAccount{})

	if search := strings.TrimSpace(c.Query("search")); search != "" {
		like := "%" + search + "%"
		q = q.Where(
			"name ILIKE ? OR login ILIKE ? OR code ILIKE ? OR email ILIKE ? OR primary_phone_number ILIKE ? OR address ILIKE ?",
			like, like, like, like, like, like,
		)
	}

	// Geo filters (code-based or ID-based)
	if geo.CountryID != nil {
		q = q.Where("country_id = ?", *geo.CountryID)
	} else if cid := strings.TrimSpace(c.Query("country_id")); cid != "" {
		q = q.Where("country_id = ?", cid)
	}
	if geo.StateID != nil {
		q = q.Where("state_id = ?", *geo.StateID)
	} else if sid := strings.TrimSpace(c.Query("state_id")); sid != "" {
		q = q.Where("state_id = ?", sid)
	}
	if geo.CityID != nil {
		q = q.Where("city_id = ?", *geo.CityID)
	} else if cid := strings.TrimSpace(c.Query("city_id")); cid != "" {
		q = q.Where("city_id = ?", cid)
	}
	if did := strings.TrimSpace(c.Query("district_id")); did != "" {
		q = q.Where("district_id = ?", did)
	}

	// Taxonomy filters
	if btid := strings.TrimSpace(c.Query("business_type_id")); btid != "" {
		q = q.Where("business_type_id = ?", btid)
	}
	if bcid := strings.TrimSpace(c.Query("business_category_id")); bcid != "" {
		q = q.Where("business_category_id = ?", bcid)
	}
	if catID := strings.TrimSpace(c.Query("category_id")); catID != "" {
		q = q.Where("business_category_id = ? OR EXISTS (SELECT 1 FROM business_account_categories bac WHERE bac.business_account_id = business_accounts.id AND bac.business_category_id = ?)", catID, catID)
	}

	// Status (supports comma-separated values)
	if statusParam := strings.TrimSpace(c.Query("status")); statusParam != "" {
		parts := strings.Split(statusParam, ",")
		statuses := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.ToUpper(strings.TrimSpace(p)); s != "" {
				statuses = append(statuses, s)
			}
		}
		if len(statuses) > 0 {
			q = q.Where("status IN ?", statuses)
		}
	}

	// Boolean flags
	boolFilters := map[string]string{
		"is_verified":         "is_verified",
		"b2b":                 "b2b",
		"is_logistics":        "is_logistics",
		"logistics_available": "logistics_available",
		"delivery_agent":      "delivery_agent",
		"is_open":             "is_open",
		"is_busy":             "is_busy",
	}
	for param, col := range boolFilters {
		if val := strings.TrimSpace(c.Query(param)); val != "" {
			q = q.Where(col+" = ?", val == "true" || val == "1")
		}
	}

	// Rating range
	if minR := strings.TrimSpace(c.Query("min_rating")); minR != "" {
		if v, err := strconv.ParseFloat(minR, 64); err == nil {
			q = q.Where("rating >= ?", v)
		}
	}
	if maxR := strings.TrimSpace(c.Query("max_rating")); maxR != "" {
		if v, err := strconv.ParseFloat(maxR, 64); err == nil {
			q = q.Where("rating <= ?", v)
		}
	}

	// Subscription / Membership
	if mid := strings.TrimSpace(c.Query("membership_id")); mid != "" {
		q = q.Where("membership_id = ?", mid)
	} else if pid := strings.TrimSpace(c.Query("plan_id")); pid != "" {
		q = q.Where("membership_id = ? OR EXISTS (SELECT 1 FROM business_subscriptions bs WHERE bs.business_id = business_accounts.id AND bs.plan_id = ? AND bs.status = 'ACTIVE' AND bs.deleted_at IS NULL)", pid, pid)
	}

	// Expiry & API Key filters
	now := time.Now().UTC()
	zeroSentinel := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	if exp := strings.TrimSpace(c.Query("expired")); exp != "" {
		if exp == "true" || exp == "1" {
			q = q.Where("expire_date > ? AND expire_date < ?", zeroSentinel, now)
		} else {
			q = q.Where("expire_date <= ? OR expire_date >= ?", zeroSentinel, now)
		}
	}
	if nearStr := strings.TrimSpace(c.Query("near_expiry_days")); nearStr != "" {
		if days, err := strconv.Atoi(nearStr); err == nil && days > 0 {
			q = q.Where("expire_date >= ? AND expire_date <= ?", now, now.AddDate(0, 0, days))
		}
	}
	if hasKey := strings.TrimSpace(c.Query("has_api_key")); hasKey != "" {
		existsSQL := `EXISTS (
			SELECT 1 FROM api_keys
			WHERE api_keys.business_id = business_accounts.id
				AND api_keys.deleted_at IS NULL
				AND api_keys.is_active = true
				AND api_keys.revoked_at IS NULL
				AND (api_keys.expires_at IS NULL OR api_keys.expires_at > ?)
		)`
		if hasKey == "true" || hasKey == "1" {
			q = q.Where(existsSQL, now)
		} else {
			q = q.Where("NOT "+existsSQL, now)
		}
	}

	// Created date range
	if fromStr := strings.TrimSpace(c.Query("created_from")); fromStr != "" {
		if t, err := parseFlexibleTime(fromStr, false); err == nil {
			q = q.Where("created_at >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("created_to")); toStr != "" {
		if t, err := parseFlexibleTime(toStr, true); err == nil {
			q = q.Where("created_at <= ?", t)
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	allowedSort := map[string]string{
		"id":           "id",
		"name":         "name",
		"rating":       "rating",
		"review_count": "review_count",
		"status":       "status",
		"expire_date":  "expire_date",
		"created_at":   "created_at",
		"updated_at":   "updated_at",
	}
	sortCol, ok := allowedSort[strings.ToLower(strings.TrimSpace(c.DefaultQuery("sort_by", "id")))]
	if !ok {
		sortCol = "id"
	}
	sortDir := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("sort_dir", "DESC")))
	if sortDir != "ASC" && sortDir != "DESC" {
		sortDir = "DESC"
	}

	var items []users.BusinessAccount
	if err := q.Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		Preload("Country").
		Preload("State").
		Preload("City").
		Order(sortCol + " " + sortDir).
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&items).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetBusinessAccount retrieves a single BusinessAccount by numeric ID or UUID code,
// with full relational preloads and live summary statistics.
func GetBusinessAccount(c *gin.Context) {
	idOrCode := strings.TrimSpace(c.Param("id"))
	q := preloadBusinessAccount(database.DB)
	if id, err := strconv.ParseUint(idOrCode, 10, 64); err == nil {
		q = q.Where("id = ?", id)
	} else {
		q = q.Where("code = ?", idOrCode)
	}

	var biz users.BusinessAccount
	if err := q.First(&biz).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var ordersCount, activeKeysCount, claimsCount int64
	now := time.Now().UTC()
	_ = database.DB.Table("orders").Where("business_id = ? AND deleted_at IS NULL", biz.ID).Count(&ordersCount).Error
	_ = database.DB.Model(&users.APIKey{}).
		Where("business_id = ? AND is_active = true AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", biz.ID, now).
		Count(&activeKeysCount).Error
	_ = database.DB.Table("order_claims").
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("orders.business_id = ? AND order_claims.deleted_at IS NULL", biz.ID).
		Count(&claimsCount).Error

	c.JSON(http.StatusOK, gin.H{
		"data": biz,
		"stats": gin.H{
			"orders_count":          ordersCount,
			"active_api_keys_count": activeKeysCount,
			"claims_count":          claimsCount,
		},
	})
}

type updateBusinessAccountRequest struct {
	Login                 *string         `json:"login"`
	Password              *string         `json:"password"`
	Name                  *string         `json:"name"`
	Description           *string         `json:"description"`
	Logo                  *string         `json:"logo"`
	Banner                *string         `json:"banner"`
	PrimaryPhoneNumber    *string         `json:"primary_phone_number"`
	PhoneNumber           *[]string       `json:"phone_number"`
	Email                 *string         `json:"email"`
	Address               *string         `json:"address"`
	BusinessCategoryID    *uint           `json:"business_category_id"`
	BusinessTypeID        *uint           `json:"business_type_id"`
	CategoryIDs           *[]uint         `json:"category_ids"`
	CountryID             *uint           `json:"country_id"`
	StateID               *uint           `json:"state_id"`
	CityID                *uint           `json:"city_id"`
	DistrictID            *uint           `json:"district_id"`
	LocationID            *uint           `json:"location_id"`
	Latitude              *float64        `json:"latitude"`
	Longitude             *float64        `json:"longitude"`
	Status                *string         `json:"status"`
	IsVerified            *bool           `json:"is_verified"`
	Delivery              *bool           `json:"delivery_agent"`
	IsOpen                *bool           `json:"is_open"`
	IsBusy                *bool           `json:"is_busy"`
	ExpireDate            *time.Time      `json:"expire_date"`
	MembershipID          *uint           `json:"membership_id"`
	WorkingHours          *map[string]any `json:"working_hours"`
	B2B                   *bool           `json:"b2b"`
	B2BCreditLimit        *float64        `json:"b2b_credit_limit"`
	B2BAvailableCredit    *float64        `json:"b2b_available_credit"`
	B2BMaxCreditTermDays  *int            `json:"b2b_max_credit_term_days"`
	B2BMinOrderAmount     *float64        `json:"b2b_min_order_amount"`
	IsLogistics           *bool           `json:"is_logistics"`
	LogisticsAvailable    *bool           `json:"logistics_available"`
	LogisticsFleetSize    *int            `json:"logistics_fleet_size"`
	PreferredLogisticsIDs *[]uint         `json:"preferred_logistics_ids"`
}

// UpdateBusinessAccount partially updates a BusinessAccount and its category associations.
func UpdateBusinessAccount(c *gin.Context) {
	var biz users.BusinessAccount
	if err := database.DB.First(&biz, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var req updateBusinessAccountRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if req.Login != nil {
		login := strings.TrimSpace(*req.Login)
		if login == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "login cannot be empty"})
			return
		}
		var dup int64
		if err := database.DB.Model(&users.BusinessAccount{}).
			Where("LOWER(TRIM(login)) = LOWER(?) AND id <> ?", login, biz.ID).
			Count(&dup).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		if dup > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "login is already in use"})
			return
		}
		biz.Login = login
	}
	if req.Password != nil && *req.Password != "" {
		if len(*req.Password) < 8 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
			return
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		biz.Password = hash
	}
	if req.Name != nil {
		biz.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		biz.Description = strings.TrimSpace(*req.Description)
	}
	if req.Logo != nil {
		biz.Logo = strings.TrimSpace(*req.Logo)
	}
	if req.Banner != nil {
		biz.Banner = strings.TrimSpace(*req.Banner)
	}
	if req.PrimaryPhoneNumber != nil {
		biz.PrimaryPhoneNumber = strings.TrimSpace(*req.PrimaryPhoneNumber)
	}
	if req.PhoneNumber != nil {
		biz.PhoneNumber = datatypes.NewJSONType(*req.PhoneNumber)
	}
	if req.Email != nil {
		biz.Email = strings.TrimSpace(*req.Email)
	}
	if req.Address != nil {
		biz.Address = strings.TrimSpace(*req.Address)
	}
	if req.BusinessCategoryID != nil {
		biz.BusinessCategoryID = req.BusinessCategoryID
	}
	if req.BusinessTypeID != nil {
		biz.BusinessTypeID = req.BusinessTypeID
	}
	if req.CountryID != nil {
		biz.CountryID = req.CountryID
	}
	if req.StateID != nil {
		biz.StateID = req.StateID
	}
	if req.CityID != nil {
		biz.CityID = req.CityID
	}
	if req.DistrictID != nil {
		biz.DistrictID = req.DistrictID
	}
	if req.LocationID != nil {
		biz.LocationID = req.LocationID
	}
	if req.Latitude != nil {
		biz.Latitude = *req.Latitude
	}
	if req.Longitude != nil {
		biz.Longitude = *req.Longitude
	}
	if req.Status != nil {
		st := users.BusinessStatus(strings.ToUpper(strings.TrimSpace(*req.Status)))
		if !validBusinessStatuses[st] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid business status"})
			return
		}
		biz.Status = st
	}
	if req.IsVerified != nil {
		biz.IsVerified = *req.IsVerified
	}
	if req.Delivery != nil {
		biz.Delivery = *req.Delivery
	}
	if req.IsOpen != nil {
		biz.IsOpen = *req.IsOpen
	}
	if req.IsBusy != nil {
		biz.IsBusy = *req.IsBusy
	}
	if req.ExpireDate != nil {
		biz.ExpireDate = *req.ExpireDate
	}
	if req.MembershipID != nil {
		biz.MembershipID = req.MembershipID
	}
	if req.WorkingHours != nil {
		biz.WorkingHours = datatypes.NewJSONType(*req.WorkingHours)
	}
	if req.B2B != nil {
		biz.B2B = *req.B2B
	}
	if req.B2BCreditLimit != nil {
		biz.B2BCreditLimit = *req.B2BCreditLimit
	}
	if req.B2BAvailableCredit != nil {
		biz.B2BAvailableCredit = *req.B2BAvailableCredit
	}
	if req.B2BMaxCreditTermDays != nil {
		biz.B2BMaxCreditTermDays = *req.B2BMaxCreditTermDays
	}
	if req.B2BMinOrderAmount != nil {
		biz.B2BMinOrderAmount = *req.B2BMinOrderAmount
	}
	if req.IsLogistics != nil {
		biz.IsLogistics = *req.IsLogistics
	}
	if req.LogisticsAvailable != nil {
		biz.LogisticsAvailable = *req.LogisticsAvailable
	}

	if err := uploadImageField(c, &biz.Logo, "businesses/logos", "logo_file", "logo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid logo image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &biz.Banner, "businesses/banners", "banner_file", "banner"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid banner image: " + err.Error()})
		return
	}
	if req.LogisticsFleetSize != nil {
		biz.LogisticsFleetSize = *req.LogisticsFleetSize
	}
	if req.PreferredLogisticsIDs != nil {
		biz.PreferredLogisticsIDs = datatypes.NewJSONType(*req.PreferredLogisticsIDs)
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&biz).Error; err != nil {
			return err
		}
		if req.CategoryIDs != nil {
			var cats []users.BusinessCategory
			if len(*req.CategoryIDs) > 0 {
				if err := tx.Where("id IN ?", *req.CategoryIDs).Find(&cats).Error; err != nil {
					return err
				}
			}
			if err := tx.Model(&biz).Association("Categories").Replace(cats); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = preloadBusinessAccount(database.DB).First(&biz, biz.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": biz})
}

// DeleteBusinessAccount soft-deletes (or hard-deletes with ?hard=true) a BusinessAccount
// and revokes its active API keys.
func DeleteBusinessAccount(c *gin.Context) {
	var biz users.BusinessAccount
	if err := database.DB.Unscoped().First(&biz, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	hard := c.Query("hard") == "true" || c.Query("hard") == "1"
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if err := tx.Model(&users.APIKey{}).
			Where("business_id = ?", biz.ID).
			Updates(map[string]any{"is_active": false, "revoked_at": &now}).Error; err != nil {
			return err
		}
		if hard {
			return tx.Unscoped().Delete(&biz).Error
		}
		return tx.Delete(&biz).Error
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	msg := "business account deleted"
	if hard {
		msg = "business account permanently deleted"
	}
	c.JSON(http.StatusOK, gin.H{"message": msg})
}

func preloadBusinessAccount(db *gorm.DB) *gorm.DB {
	return db.Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		Preload("Country").
		Preload("State").
		Preload("City").
		Preload("District").
		Preload("Location").
		Preload("Branches").
		Preload("Employees").
		Preload("APIKeys")
}
