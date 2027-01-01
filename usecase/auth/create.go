package auth

import (
	"context"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"

	"github.com/wheatandcat/memoir-backend/graph/model"
	"github.com/wheatandcat/memoir-backend/repository"
	ce "github.com/wheatandcat/memoir-backend/usecase/custom_error"
)

type Auth struct {
	UserID    string
	CreatedAt time.Time
}

// CreateAuthUser 認証ユーザー作成
func (uci *useCaseImpl) CreateAuthUser(ctx context.Context, f *firestore.Client, input *model.NewAuthUser, u *repository.User, mu *model.AuthUser) (string, error) {
	displayName := ""

	app, err := repository.FirebaseApp(ctx)
	if err != nil {
		return displayName, ce.CustomError(err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return displayName, ce.CustomError(err)
	}
	user, err := client.GetUser(ctx, u.FirebaseUID)
	if err != nil {
		return displayName, ce.CustomError(err)
	}

	arr1 := strings.Split(user.Email, "@")
	if len(arr1) > 0 {
		displayName = arr1[0]
	}

	u.DisplayName = displayName

	displayName, err = linkAuthUser(ctx, f, input, u, mu)

	return displayName, ce.CustomError(err)
}

// linkAuthUser FirebaseUIDとユーザーを紐付ける
// 他人のユーザーを上書きしないように、対象ユーザーの状態を同一トランザクション内で検証する
func linkAuthUser(ctx context.Context, f *firestore.Client, input *model.NewAuthUser, u *repository.User, mu *model.AuthUser) (string, error) {
	displayName := u.DisplayName

	aref := f.Collection("auth").Doc(u.FirebaseUID)
	uref := f.Collection("users").Doc(u.ID)
	err := f.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		_, err := tx.Get(aref)
		if err == nil {
			// 既にユーザー作成済みの場合は更新しないで完了
			return nil
		}
		if repository.GrpcErrorStatusCode(err) != codes.NotFound {
			return ce.CustomError(err)
		}

		ds, err := tx.Get(uref)
		if err != nil && repository.GrpcErrorStatusCode(err) != codes.NotFound {
			return ce.CustomError(err)
		}
		exist := err == nil

		a := Auth{
			UserID:    mu.ID,
			CreatedAt: mu.CreatedAt,
		}

		if input.IsNewUser {
			if exist {
				return ce.CustomError(ce.NewAlreadyExists("既に使用されているユーザーIDです"))
			}

			u.CreatedAt = mu.CreatedAt

			if err := tx.Set(aref, a); err != nil {
				return ce.CustomError(err)
			}

			return ce.CustomError(tx.Create(uref, u))
		}

		if !exist {
			return ce.CustomError(ce.NewNotFoundError("ユーザーが存在しません"))
		}

		var current repository.User
		if err := ds.DataTo(&current); err != nil {
			return ce.CustomError(err)
		}
		if current.FirebaseUID != "" && current.FirebaseUID != u.FirebaseUID {
			return ce.CustomError(ce.NewAlreadyExists("既に他の認証ユーザーに紐付いています"))
		}

		uu := []firestore.Update{{Path: "FirebaseUID", Value: u.FirebaseUID}}
		if current.DisplayName == "" {
			// 名前が空ならメールアドレスで設定
			uu = append(uu, firestore.Update{Path: "DisplayName", Value: u.DisplayName})
		} else {
			displayName = current.DisplayName
		}

		if err := tx.Set(aref, a); err != nil {
			return ce.CustomError(err)
		}

		return ce.CustomError(tx.Update(uref, uu))
	})

	return displayName, ce.CustomError(err)
}
