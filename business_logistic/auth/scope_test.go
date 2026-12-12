package auth

import (
	"caravan/pkg/models/users"
	"testing"
)

func TestIsLogisticBusiness(t *testing.T) {
	tests := []struct {
		name string
		biz  *users.BusinessAccount
		want bool
	}{
		{
			name: "is_logistics true allowed",
			biz:  &users.BusinessAccount{UserRole: "business", IsLogistics: true},
			want: true,
		},
		{
			name: "business_logistic role allowed",
			biz:  &users.BusinessAccount{UserRole: "business_logistic"},
			want: true,
		},
		{
			name: "standard business excluded",
			biz:  &users.BusinessAccount{UserRole: "business", IsLogistics: false},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLogisticBusiness(tc.biz); got != tc.want {
				t.Fatalf("IsLogisticBusiness() = %v, want %v", got, tc.want)
			}
		})
	}
}
