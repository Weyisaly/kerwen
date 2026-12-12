package handlers

import (
	"caravan/shared/pkg/models/location"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const defaultDashboardCurrency = "TMT"

// geoFilter holds resolved location IDs from country_code, state_code, and city_code query params.
type geoFilter struct {
	CountryCode string `json:"country_code,omitempty"`
	StateCode   string `json:"state_code,omitempty"`
	CityCode    string `json:"city_code,omitempty"`
	CountryID   *uint  `json:"country_id,omitempty"`
	StateID     *uint  `json:"state_id,omitempty"`
	CityID      *uint  `json:"city_id,omitempty"`
}

func (g geoFilter) active() bool {
	return g.CountryID != nil || g.StateID != nil || g.CityID != nil
}

// businessSubquery returns a *gorm.DB subquery selecting matching business_accounts.id.
func (g geoFilter) businessSubquery(db *gorm.DB) *gorm.DB {
	q := db.Table("business_accounts").Select("id").Where("deleted_at IS NULL")
	if g.CountryID != nil {
		q = q.Where("country_id = ?", *g.CountryID)
	}
	if g.StateID != nil {
		q = q.Where("state_id = ?", *g.StateID)
	}
	if g.CityID != nil {
		q = q.Where("city_id = ?", *g.CityID)
	}
	return q
}

// deliveryAgentSubquery returns a *gorm.DB subquery selecting matching delivery_agents.id.
func (g geoFilter) deliveryAgentSubquery(db *gorm.DB) *gorm.DB {
	q := db.Table("delivery_agents").Select("id").Where("deleted_at IS NULL")
	if g.CountryID != nil {
		q = q.Where("country_id = ?", *g.CountryID)
	}
	if g.StateID != nil {
		q = q.Where("city_id IN (?)", db.Table("cities").Select("id").Where("state_id = ? AND deleted_at IS NULL", *g.StateID))
	}
	if g.CityID != nil {
		q = q.Where("city_id = ?", *g.CityID)
	}
	return q
}

func (g geoFilter) applyToDeliveryAgentQuery(db *gorm.DB, q *gorm.DB) *gorm.DB {
	if g.CountryID != nil {
		q = q.Where("country_id = ?", *g.CountryID)
	}
	if g.StateID != nil {
		q = q.Where("city_id IN (?)", db.Table("cities").Select("id").Where("state_id = ? AND deleted_at IS NULL", *g.StateID))
	}
	if g.CityID != nil {
		q = q.Where("city_id = ?", *g.CityID)
	}
	return q
}

func resolveGeoFilter(c *gin.Context, db *gorm.DB) (geoFilter, error) {
	var f geoFilter
	countryCode := strings.ToUpper(strings.TrimSpace(c.Query("country_code")))
	stateCode := strings.ToUpper(strings.TrimSpace(c.Query("state_code")))
	cityCode := strings.TrimSpace(c.Query("city_code"))

	if countryCode != "" {
		var country location.Country
		q := db.Model(&location.Country{})
		if id, err := strconv.ParseUint(countryCode, 10, 64); err == nil {
			q = q.Where("id = ?", id)
		} else {
			q = q.Where("UPPER(code) = ?", countryCode)
		}
		if err := q.First(&country).Error; err != nil {
			return f, fmt.Errorf("country_code %q not found", countryCode)
		}
		f.CountryCode = country.Code
		f.CountryID = &country.ID
	}

	if stateCode != "" {
		var state location.State
		q := db.Model(&location.State{})
		if f.CountryID != nil {
			q = q.Where("country_id = ?", *f.CountryID)
		}
		if id, err := strconv.ParseUint(stateCode, 10, 64); err == nil {
			q = q.Where("id = ?", id)
		} else {
			q = q.Where("UPPER(code) = ?", stateCode)
		}
		if err := q.First(&state).Error; err != nil {
			return f, fmt.Errorf("state_code %q not found", stateCode)
		}
		f.StateCode = state.Code
		f.StateID = &state.ID
	}

	if cityCode != "" {
		var city location.City
		q := db.Model(&location.City{})
		if f.CountryID != nil {
			q = q.Where("country_id = ?", *f.CountryID)
		}
		if f.StateID != nil {
			q = q.Where("state_id = ?", *f.StateID)
		}
		if id, err := strconv.ParseUint(cityCode, 10, 64); err == nil {
			q = q.Where("id = ?", id)
		} else {
			q = q.Where("LOWER(postal_code) = LOWER(?) OR LOWER(name) = LOWER(?)", cityCode, cityCode)
		}
		if err := q.First(&city).Error; err != nil {
			return f, fmt.Errorf("city_code %q not found", cityCode)
		}
		f.CityCode = cityCode
		f.CityID = &city.ID
	}

	return f, nil
}

// currencyConverter converts amounts from any source currency into targetCurrency
// using active CurrencyRate rows (direct, inverse, or 2-hop via TMT/USD).
type currencyConverter struct {
	target  string
	direct  map[string]map[string]float64
	applied map[string]float64
	missing map[string]bool
}

func newCurrencyConverter(target string, rates []location.CurrencyRate) *currencyConverter {
	target = strings.ToUpper(strings.TrimSpace(target))
	if target == "" {
		target = defaultDashboardCurrency
	}
	direct := make(map[string]map[string]float64)
	addEdge := func(from, to string, rate float64) {
		if from == "" || to == "" || rate <= 0 {
			return
		}
		if direct[from] == nil {
			direct[from] = make(map[string]float64)
		}
		direct[from][to] = rate
	}

	for _, r := range rates {
		if !r.IsActive || r.Rate <= 0 {
			continue
		}
		from := strings.ToUpper(strings.TrimSpace(r.FromCurrency))
		to := strings.ToUpper(strings.TrimSpace(r.ToCurrency))
		addEdge(from, to, r.Rate)
		// Register inverse if not explicitly defined
		if direct[to] == nil || direct[to][from] == 0 {
			addEdge(to, from, 1.0/r.Rate)
		}
	}

	return &currencyConverter{
		target:  target,
		direct:  direct,
		applied: make(map[string]float64),
		missing: make(map[string]bool),
	}
}

func (cc *currencyConverter) rateFrom(src string) float64 {
	src = strings.ToUpper(strings.TrimSpace(src))
	if src == "" {
		src = defaultDashboardCurrency
	}
	if src == cc.target {
		return 1.0
	}
	if r, ok := cc.direct[src][cc.target]; ok && r > 0 {
		cc.applied[src] = r
		return r
	}
	// 2-hop bridge via any intermediate currency (e.g. TMT or USD)
	for mid, r1 := range cc.direct[src] {
		if r2, ok := cc.direct[mid][cc.target]; ok && r1 > 0 && r2 > 0 {
			rate := r1 * r2
			cc.applied[src] = rate
			return rate
		}
	}
	cc.missing[src] = true
	return 1.0
}

func (cc *currencyConverter) convert(amount float64, srcCurrency string) float64 {
	if amount == 0 {
		return 0
	}
	return amount * cc.rateFrom(srcCurrency)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
