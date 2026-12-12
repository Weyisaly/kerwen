package auth

import (
	"caravan/shared/pkg/models/users"
	"testing"
)

func TestIsCafeBusiness(t *testing.T) {
	tests := []struct {
		name string
		biz  *users.BusinessAccount
		want bool
	}{
		{
			name: "cafe role allowed",
			biz:  &users.BusinessAccount{UserRole: "business_cafe"},
			want: true,
		},
		{
			name: "cafe business type allowed",
			biz:  &users.BusinessAccount{UserRole: "business", BusinessType: &users.BusinessType{Slug: "cafe-restaurant"}},
			want: true,
		},
		{
			name: "logistics excluded even with cafe type",
			biz:  &users.BusinessAccount{UserRole: "business_cafe", IsLogistics: true},
			want: false,
		},
		{
			name: "standard retail excluded",
			biz:  &users.BusinessAccount{UserRole: "business", BusinessType: &users.BusinessType{Slug: "electronics"}},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsCafeBusiness(tc.biz); got != tc.want {
				t.Fatalf("IsCafeBusiness() = %v, want %v", got, tc.want)
			}
		})
	}
}
