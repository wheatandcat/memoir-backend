package model

import (
	"regexp"

	validation "github.com/go-ozzo/ozzo-validation"

	ce "github.com/wheatandcat/memoir-backend/usecase/custom_error"
)

// newUserIDPattern 新規作成時に許可するユーザーIDの形式
// "_"は共有系ドキュメントIDの区切り文字、"/"はFirestoreのパス区切りのため許可しない
var newUserIDPattern = regexp.MustCompile(`^[0-9A-Za-z-]{1,128}$`)

// existingUserIDPattern 既存ユーザーの指定時に許可するユーザーIDの形式
var existingUserIDPattern = regexp.MustCompile(`^[^/]+$`)

func (r NewUser) Validate() error {
	return validateUserID(r.ID, newUserIDPattern)
}

func (r NewAuthUser) Validate() error {
	if r.IsNewUser {
		return validateUserID(r.ID, newUserIDPattern)
	}

	return validateUserID(r.ID, existingUserIDPattern)
}

func validateUserID(id string, pattern *regexp.Regexp) error {
	if !pattern.MatchString(id) {
		return ce.NewValidationError("ユーザーIDの形式が正しくありません")
	}

	return nil
}

func (r UpdateUser) Validate() error {
	if err := validation.ValidateStruct(&r,
		validation.Field(
			&r.DisplayName,
			validation.Required.Error("名前の入力は必須です"),
			validation.RuneLength(1, 30).Error("名前は最大30文字までです"),
		),
	); err != nil {
		return ce.NewValidationError(err.Error())
	}

	return nil
}

func (r NewItem) Validate() error {
	if err := validation.ValidateStruct(&r,
		validation.Field(
			&r.Title,
			validation.Required.Error("タイトルの入力は必須です"),
			validation.RuneLength(1, 100).Error("タイトルは最大100文字までです"),
		),
	); err != nil {
		return ce.NewValidationError(err.Error())
	}

	return nil
}

func (r UpdateItem) Validate() error {
	if err := validation.ValidateStruct(&r,
		validation.Field(
			&r.Title,
			validation.Required.Error("タイトルの入力は必須です"),
			validation.RuneLength(1, 100).Error("タイトルは最大100文字までです"),
		),
	); err != nil {
		return ce.NewValidationError(err.Error())
	}

	return nil
}
