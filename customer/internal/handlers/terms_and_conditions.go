package handlers

import (
	"bytes"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/system"
	"caravan/shared/pkg/utils"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const maxTermsHTMLBytes = 5 << 20 // 5 MB

var validTermsAudiences = map[system.TermsAudience]bool{
	system.TermsAudienceCustomer: true,
	system.TermsAudienceBusiness: true,
	system.TermsAudienceDelivery: true,
}

func saveTermsHTMLFile(c *gin.Context, formKeys ...string) (fileURL, origName, htmlBody string, uploaded bool, err error) {
	var file *multipart.FileHeader
	for _, key := range formKeys {
		f, fErr := c.FormFile(key)
		if fErr == nil && f != nil {
			file = f
			break
		}
	}
	if file == nil {
		return "", "", "", false, nil
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".html" && ext != ".htm" {
		return "", "", "", false, errors.New("only .html or .htm files are allowed")
	}

	src, err := file.Open()
	if err != nil {
		return "", "", "", false, errors.New("failed to open uploaded html file")
	}
	defer src.Close()

	limited := io.LimitReader(src, maxTermsHTMLBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", "", "", false, errors.New("failed to read uploaded html file")
	}
	if len(data) == 0 {
		return "", "", "", false, errors.New("uploaded html file is empty")
	}
	if len(data) > maxTermsHTMLBytes {
		return "", "", "", false, errors.New("html file exceeds 5MB limit")
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", "", "", false, errors.New("uploaded file must be valid UTF-8 HTML text")
	}

	termsDir := filepath.Join(utils.StorageRoot(), "terms")
	if err := os.MkdirAll(termsDir, 0o755); err != nil {
		return "", "", "", false, errors.New("failed to prepare terms upload directory")
	}

	storedName := uuid.NewString() + ".html"
	dstPath := filepath.Join(termsDir, storedName)
	if err := os.WriteFile(dstPath, data, 0o644); err != nil {
		return "", "", "", false, errors.New("failed to store html file")
	}

	return "/uploads/terms/" + storedName, filepath.Base(file.Filename), string(data), true, nil
}

// CreateTermsAndCondition creates a new Terms & Conditions entry for CUSTOMER, BUSINESS, or DELIVERY.
// Accepts multipart/form-data (uploading an .html/.htm file via `file` or `html_file`) or JSON (`content_html`).
func CreateTermsAndCondition(c *gin.Context) {
	var item system.TermsAndCondition
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item.Audience = system.TermsAudience(strings.ToUpper(strings.TrimSpace(string(item.Audience))))
	if !validTermsAudiences[item.Audience] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "audience must be CUSTOMER, BUSINESS, or DELIVERY"})
		return
	}
	item.Title = strings.TrimSpace(item.Title)
	if item.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}

	fileURL, origName, htmlBody, uploaded, err := saveTermsHTMLFile(c, "file", "html_file", "html")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if uploaded {
		item.FileURL = fileURL
		item.FileName = origName
		item.ContentHTML = htmlBody
	} else if strings.TrimSpace(item.ContentHTML) == "" && strings.TrimSpace(item.FileURL) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "an HTML file (file/html_file) or content_html is required"})
		return
	}

	adminID := middleware.GetUserID(c)
	item.CreatedByAdminID = &adminID
	item.UpdatedByAdminID = &adminID
	if item.IsActive && item.PublishedAt == nil {
		now := time.Now().UTC()
		item.PublishedAt = &now
	}

	deactivateOthers := c.Query("deactivate_others") == "true" || c.PostForm("deactivate_others") == "true"
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if item.IsActive && deactivateOthers {
			if err := tx.Model(&system.TermsAndCondition{}).
				Where("audience = ? AND language = ? AND is_active = true", item.Audience, item.Language).
				Update("is_active", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&item).Error
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": item})
}

// ListTermsAndConditions returns paginated Terms & Conditions with audience, language, version, and active filters.
func ListTermsAndConditions(c *gin.Context) {
	q := database.DB.Model(&system.TermsAndCondition{})
	q = applySearchILIKE(q, c.Query("search"), "title", "version", "code", "file_name", "notes")
	q = applyUpperInParam(c, q, "audience", "audience")
	q = applyStrParam(c, q, "language", "language")
	q = applyStrParam(c, q, "version", "version")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[system.TermsAndCondition](c, q, "id", "audience", "version", "published_at", "created_at")
}

// GetTermsAndCondition retrieves a single Terms & Conditions record by numeric ID or UUID code.
func GetTermsAndCondition(c *gin.Context) {
	idOrCode := strings.TrimSpace(c.Param("id"))
	q := database.DB.Model(&system.TermsAndCondition{})
	if id, err := strconv.ParseUint(idOrCode, 10, 64); err == nil {
		q = q.Where("id = ?", id)
	} else {
		q = q.Where("code = ?", idOrCode)
	}
	var item system.TermsAndCondition
	if err := q.First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "terms and conditions record not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// UpdateTermsAndCondition updates metadata, HTML content, or replaces the uploaded HTML file.
func UpdateTermsAndCondition(c *gin.Context) {
	var item system.TermsAndCondition
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "terms and conditions record not found"})
		return
	}

	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item.Audience = system.TermsAudience(strings.ToUpper(strings.TrimSpace(string(item.Audience))))
	if !validTermsAudiences[item.Audience] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "audience must be CUSTOMER, BUSINESS, or DELIVERY"})
		return
	}

	fileURL, origName, htmlBody, uploaded, err := saveTermsHTMLFile(c, "file", "html_file", "html")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if uploaded {
		item.FileURL = fileURL
		item.FileName = origName
		item.ContentHTML = htmlBody
	}

	adminID := middleware.GetUserID(c)
	item.UpdatedByAdminID = &adminID
	if item.IsActive && item.PublishedAt == nil {
		now := time.Now().UTC()
		item.PublishedAt = &now
	}

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// ActivateTermsAndCondition activates a Terms & Conditions document (and optionally deactivates others with ?exclusive=true).
func ActivateTermsAndCondition(c *gin.Context) {
	var item system.TermsAndCondition
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "terms and conditions record not found"})
		return
	}

	now := time.Now().UTC()
	adminID := middleware.GetUserID(c)
	exclusive := c.Query("exclusive") == "true" || c.Query("exclusive") == "1"

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if exclusive {
			if err := tx.Model(&system.TermsAndCondition{}).
				Where("audience = ? AND language = ? AND id <> ?", item.Audience, item.Language, item.ID).
				Update("is_active", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&item).Updates(map[string]any{
			"is_active":           true,
			"published_at":        &now,
			"updated_by_admin_id": &adminID,
		}).Error
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.First(&item, item.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// DeactivateTermsAndCondition sets is_active = false on a Terms & Conditions document.
func DeactivateTermsAndCondition(c *gin.Context) {
	var item system.TermsAndCondition
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "terms and conditions record not found"})
		return
	}
	adminID := middleware.GetUserID(c)
	if err := database.DB.Model(&item).Updates(map[string]any{
		"is_active":           false,
		"updated_by_admin_id": &adminID,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	_ = database.DB.First(&item, item.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// DeleteTermsAndCondition soft-deletes (or hard-deletes with ?hard=true) a Terms & Conditions document.
func DeleteTermsAndCondition(c *gin.Context) {
	var item system.TermsAndCondition
	if err := database.DB.Unscoped().First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "terms and conditions record not found"})
		return
	}

	hard := c.Query("hard") == "true" || c.Query("hard") == "1"
	if hard {
		if item.FileURL != "" && strings.HasPrefix(item.FileURL, "/uploads/terms/") {
			name := strings.TrimPrefix(item.FileURL, "/uploads/terms/")
			_ = os.Remove(filepath.Join(utils.StorageRoot(), "terms", filepath.Base(name)))
		}
		if err := database.DB.Unscoped().Delete(&item).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "terms and conditions permanently deleted"})
		return
	}

	if err := database.DB.Delete(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "terms and conditions deleted"})
}

// PublicListTermsAndConditions returns active Terms & Conditions for customer, business, or delivery_agent apps.
func PublicListTermsAndConditions(c *gin.Context) {
	q := database.DB.Model(&system.TermsAndCondition{}).Where("is_active = ?", true)
	q = applyUpperInParam(c, q, "audience", "audience")
	q = applyStrParam(c, q, "language", "language")
	var items []system.TermsAndCondition
	if err := q.Order("published_at DESC, id DESC").Find(&items).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// PublicRenderTermsHTML serves the latest active HTML document directly as text/html for the requested audience.
func PublicRenderTermsHTML(c *gin.Context) {
	audience := system.TermsAudience(strings.ToUpper(strings.TrimSpace(c.Param("audience"))))
	if !validTermsAudiences[audience] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "audience must be CUSTOMER, BUSINESS, or DELIVERY"})
		return
	}

	q := database.DB.Model(&system.TermsAndCondition{}).
		Where("audience = ? AND is_active = ?", audience, true)
	if lang := strings.TrimSpace(c.Query("language")); lang != "" {
		q = q.Where("language = ?", lang)
	}

	var item system.TermsAndCondition
	if err := q.Order("published_at DESC, id DESC").First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active terms and conditions found for audience"})
		return
	}

	html := item.ContentHTML
	if html == "" && strings.HasPrefix(item.FileURL, "/uploads/terms/") {
		name := strings.TrimPrefix(item.FileURL, "/uploads/terms/")
		if raw, err := os.ReadFile(filepath.Join(utils.StorageRoot(), "terms", filepath.Base(name))); err == nil {
			html = string(raw)
		}
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}
