package location

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// ErrInvalidVillageRef is returned when a village reference cannot be used on an address.
var ErrInvalidVillageRef = errors.New("invalid village")

// ResolveVillageRef checks that an optional village exists, is active and lies in
// *districtID. When *districtID is nil it is filled from the village.
// A nil or zero villageID is accepted and leaves districtID untouched.
func ResolveVillageRef(db *gorm.DB, villageID *uint, districtID **uint) error {
	if villageID == nil || *villageID == 0 {
		return nil
	}
	var v Village
	err := db.Select("id", "district_id", "is_active").First(&v, *villageID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%w: village %d not found", ErrInvalidVillageRef, *villageID)
	}
	if err != nil {
		return err
	}
	if !v.IsActive {
		return fmt.Errorf("%w: village %d is inactive", ErrInvalidVillageRef, *villageID)
	}
	if *districtID == nil || **districtID == 0 {
		d := v.DistrictID
		*districtID = &d
		return nil
	}
	if **districtID != v.DistrictID {
		return fmt.Errorf("%w: village %d is not in district %d", ErrInvalidVillageRef, *villageID, **districtID)
	}
	return nil
}
