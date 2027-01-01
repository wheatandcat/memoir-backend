package auth

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"

	"github.com/wheatandcat/memoir-backend/graph/model"
	"github.com/wheatandcat/memoir-backend/repository"
	ce "github.com/wheatandcat/memoir-backend/usecase/custom_error"
)

// TestSecurityLinkAuthUser 他人のユーザーに自分のFirebaseUIDを紐付けられないことを確認する
func TestSecurityLinkAuthUser(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("FIRESTORE_EMULATOR_HOSTが未設定のためスキップ")
	}

	ctx := context.Background()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		seed            *repository.User
		isNewUser       bool
		wantCode        string
		wantFirebaseUID string
		wantDisplayName string
	}{
		{
			name:            "認証済みの他人のIDは紐付けできない",
			seed:            &repository.User{ID: "target", FirebaseUID: "fb-victim", DisplayName: "victim"},
			wantCode:        ce.CodeAlreadyExists,
			wantFirebaseUID: "fb-victim",
			wantDisplayName: "victim",
		},
		{
			name:            "新規作成で認証済みの他人のIDは上書きできない",
			seed:            &repository.User{ID: "target", FirebaseUID: "fb-victim", DisplayName: "victim"},
			isNewUser:       true,
			wantCode:        ce.CodeAlreadyExists,
			wantFirebaseUID: "fb-victim",
			wantDisplayName: "victim",
		},
		{
			name:            "新規作成で未認証の既存IDは上書きできない",
			seed:            &repository.User{ID: "target", DisplayName: "guest"},
			isNewUser:       true,
			wantCode:        ce.CodeAlreadyExists,
			wantDisplayName: "guest",
		},
		{
			name:     "存在しないIDは紐付けできない",
			wantCode: ce.CodeNotFound,
		},
		{
			name:            "未認証ユーザーは紐付けできる",
			seed:            &repository.User{ID: "target", DisplayName: "guest"},
			wantFirebaseUID: "fb-me",
			wantDisplayName: "guest",
		},
		{
			name:            "未認証ユーザーの名前が空の場合はメールアドレスから設定する",
			seed:            &repository.User{ID: "target"},
			wantFirebaseUID: "fb-me",
			wantDisplayName: "mail-name",
		},
		{
			name:            "新規ユーザーを作成できる",
			isNewUser:       true,
			wantFirebaseUID: "fb-me",
			wantDisplayName: "mail-name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := firestore.NewClient(ctx, "demo-"+uuid.NewString()[:8])
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()

			if tt.seed != nil {
				if _, err := f.Collection("users").Doc("target").Set(ctx, tt.seed); err != nil {
					t.Fatal(err)
				}
			}

			input := &model.NewAuthUser{ID: "target", IsNewUser: tt.isNewUser}
			u := &repository.User{ID: "target", FirebaseUID: "fb-me", DisplayName: "mail-name", UpdatedAt: now}
			mu := &model.AuthUser{ID: "target", CreatedAt: now, UpdatedAt: now}

			displayName, err := linkAuthUser(ctx, f, input, u, mu)

			aref := f.Collection("auth").Doc("fb-me")
			if tt.wantCode != "" {
				var re ce.RequestError
				if !errors.As(err, &re) || re.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
				if _, err := aref.Get(ctx); err == nil {
					t.Error("拒否した場合にauthが作成されている")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if displayName != tt.wantDisplayName {
					t.Errorf("displayName = %q, want %q", displayName, tt.wantDisplayName)
				}
				if _, err := aref.Get(ctx); err != nil {
					t.Errorf("authが作成されていない: %v", err)
				}
			}

			if tt.seed == nil && tt.wantCode != "" {
				return
			}
			ds, err := f.Collection("users").Doc("target").Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var got repository.User
			if err := ds.DataTo(&got); err != nil {
				t.Fatal(err)
			}
			if got.FirebaseUID != tt.wantFirebaseUID || got.DisplayName != tt.wantDisplayName {
				t.Errorf("user = %+v, want FirebaseUID=%q DisplayName=%q", got, tt.wantFirebaseUID, tt.wantDisplayName)
			}
		})
	}
}
