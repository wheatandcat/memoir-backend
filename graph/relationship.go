package graph

import (
	"context"
	"strings"

	"cloud.google.com/go/firestore"
	"github.com/wheatandcat/memoir-backend/graph/model"
	"github.com/wheatandcat/memoir-backend/repository"
	ce "github.com/wheatandcat/memoir-backend/usecase/custom_error"
)

// DeleteRelationship 共有ユーザーを解除する
func (g *Graph) DeleteRelationship(ctx context.Context, followedID string) (*model.Relationship, error) {
	if !g.Client.AuthToken.Valid(ctx) {
		return nil, ce.CustomError(ce.NewInvalidAuthError("invalid authorization"))
	}

	r1 := &model.Relationship{
		FollowerID: g.UserID,
		FollowedID: followedID,
	}
	r2 := &model.Relationship{
		FollowerID: followedID,
		FollowedID: g.UserID,
	}

	err := g.FirestoreClient.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {

		if err := g.App.RelationshipRepository.Delete(ctx, g.FirestoreClient, tx, r1); err != nil {
			return err
		}
		if err := g.App.RelationshipRepository.Delete(ctx, g.FirestoreClient, tx, r2); err != nil {
			return err
		}

		// 解除後に古い申請を使って共有を復活できないように、双方の申請も削除する
		for _, r := range []*model.Relationship{r1, r2} {
			rr := &model.RelationshipRequest{FollowerID: r.FollowerID, FollowedID: r.FollowedID}
			if err := g.App.RelationshipRequestRepository.Delete(ctx, g.FirestoreClient, tx, rr); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, ce.CustomError(err)
	}

	return r1, nil
}

// GetRelationships 共有ユーザーを取得する
func (g *Graph) GetRelationships(ctx context.Context, input model.InputRelationships, userSkip bool) (*model.Relationships, error) {
	t := g.Client.Time
	if !g.Client.AuthToken.Valid(ctx) {
		ibp := &model.Relationships{
			PageInfo: &model.PageInfo{},
			Edges:    []*model.RelationshipEdge{},
		}
		return ibp, nil
	}

	cursor := repository.RelationshipCursor{
		FollowerID: "",
		FollowedID: "",
	}

	cursorDate := strings.Split(*input.After, "/")
	if len(cursorDate) > 1 {
		cursor = repository.RelationshipCursor{
			FollowerID: cursorDate[0],
			FollowedID: cursorDate[1],
		}
	}

	items, err := g.App.RelationshipRepository.FindByFollowedID(ctx, g.FirestoreClient, g.UserID, input.First, cursor)
	if err != nil {
		return nil, ce.CustomError(err)
	}

	userID := []string{}
	for _, i := range items {
		userID = append(userID, i.FollowerID)
	}
	users := []*model.User{}

	if !userSkip && len(userID) > 0 {
		users, err = g.App.UserRepository.FindInUID(ctx, g.FirestoreClient, userID)
		if err != nil {
			return nil, ce.CustomError(err)
		}

	}

	rres := make([]*model.RelationshipEdge, len(items))

	for index, i := range items {
		items[index].CreatedAt = t.Location(i.CreatedAt)
		items[index].UpdatedAt = t.Location(i.UpdatedAt)

		user := &model.User{}

		for _, u := range users {

			if u.ID == i.FollowerID {
				user = u
			}

		}

		items[index].User = user

		rres[index] = &model.RelationshipEdge{
			Node:   items[index],
			Cursor: i.FollowedID + "/" + i.FollowerID,
		}

	}

	pi := &model.PageInfo{
		HasNextPage: false,
		EndCursor:   "",
	}

	if len(rres) > 0 {
		pi.HasNextPage = input.First == len(items)
		pi.EndCursor = rres[len(items)-1].Cursor
	}
	ibp := &model.Relationships{
		Edges:    rres,
		PageInfo: pi,
	}

	return ibp, nil
}
