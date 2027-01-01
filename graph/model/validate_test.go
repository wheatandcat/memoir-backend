package model_test

import (
	"strings"
	"testing"

	"github.com/wheatandcat/memoir-backend/graph/model"
)

func TestValidateUserID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		id         string
		newOK      bool
		existingOK bool
	}{
		{name: "UUID", id: "175edddb-ea49-4a4e-93c7-5771a98ed296", newOK: true, existingOK: true},
		{name: "空文字", id: "", newOK: false, existingOK: false},
		{name: "区切り文字の_を含む", id: "victim_x", newOK: false, existingOK: true},
		{name: "パス区切りの/を含む", id: "victim/items/x", newOK: false, existingOK: false},
		{name: "末尾に改行を含む", id: "victim\n", newOK: false, existingOK: true},
		{name: "長すぎる", id: strings.Repeat("a", 129), newOK: false, existingOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := (model.NewUser{ID: tt.id}).Validate(); (err == nil) != tt.newOK {
				t.Errorf("NewUser: err = %v, want ok = %v", err, tt.newOK)
			}
			if err := (model.NewAuthUser{ID: tt.id, IsNewUser: true}).Validate(); (err == nil) != tt.newOK {
				t.Errorf("NewAuthUser(isNewUser=true): err = %v, want ok = %v", err, tt.newOK)
			}
			if err := (model.NewAuthUser{ID: tt.id, IsNewUser: false}).Validate(); (err == nil) != tt.existingOK {
				t.Errorf("NewAuthUser(isNewUser=false): err = %v, want ok = %v", err, tt.existingOK)
			}
		})
	}
}
