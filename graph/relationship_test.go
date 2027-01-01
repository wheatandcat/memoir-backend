package graph_test

import (
	"context"
	"testing"

	"cloud.google.com/go/firestore"
	"github.com/google/go-cmp/cmp"
	"gopkg.in/go-playground/assert.v1"

	"github.com/wheatandcat/memoir-backend/client/timegen"
	"github.com/wheatandcat/memoir-backend/client/uuidgen"
	"github.com/wheatandcat/memoir-backend/graph"
	"github.com/wheatandcat/memoir-backend/graph/model"
	"github.com/wheatandcat/memoir-backend/repository"

	moq_repository "github.com/wheatandcat/memoir-backend/repository/moq"
)

func TestDeleteRelationship(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	rr := &model.Relationship{
		FollowerID: "test",
		FollowedID: "test",
	}

	g := newGraph(ctx)

	relationshipRepositoryMock := &moq_repository.RelationshipInterfaceMock{
		DeleteFunc: func(ctx context.Context, f *firestore.Client, batch *firestore.Transaction, i *model.Relationship) error {
			return nil
		},
	}

	g.App.RelationshipRepository = relationshipRepositoryMock
	g.App.RelationshipRequestRepository = &moq_repository.RelationshipRequestInterfaceMock{
		DeleteFunc: func(ctx context.Context, f *firestore.Client, tx *firestore.Transaction, i *model.RelationshipRequest) error {
			return nil
		},
	}

	tests := []struct {
		name   string
		param  string
		result *model.Relationship
	}{
		{
			name:   "共有ユーザーを解除する",
			param:  "test",
			result: rr,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, _ := g.DeleteRelationship(ctx, tt.param)
			diff := cmp.Diff(r, tt.result)
			if diff != "" {
				t.Errorf("differs: (-got +want)\n%s", diff)
			} else {
				assert.Equal(t, diff, "")
			}
		})
	}

}

func TestGetRelationships(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	client := &graph.Client{
		UUID: &uuidgen.UUID{},
		Time: &timegen.Time{},
	}

	date := client.Time.ParseInLocation("2020-01-01T00:00:00")

	user := &model.User{
		ID:          "test",
		DisplayName: "",
		Image:       "",
		CreatedAt:   date,
		UpdatedAt:   date,
	}

	rr := []*model.Relationship{{
		ID:         "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
		FollowerID: "test",
		FollowedID: "test",
		CreatedAt:  date,
		UpdatedAt:  date,
		User:       user,
	}}

	rres := []*model.RelationshipEdge{{
		Node: &model.Relationship{
			ID:         "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			FollowerID: "test",
			FollowedID: "test",
			CreatedAt:  date,
			UpdatedAt:  date,
			User:       user,
		},
		Cursor: "test/test",
	}}

	rrs := &model.Relationships{
		PageInfo: &model.PageInfo{
			EndCursor:   "test/test",
			HasNextPage: false,
		},
		Edges: rres,
	}

	users := []*model.User{{
		ID:          "test",
		DisplayName: "",
		Image:       "",
		CreatedAt:   date,
		UpdatedAt:   date,
	}}

	g := newGraph(ctx)

	relationshipRepositoryMock := &moq_repository.RelationshipInterfaceMock{
		FindByFollowedIDFunc: func(ctx context.Context, f *firestore.Client, userID string, first int, cursor repository.RelationshipCursor) ([]*model.Relationship, error) {
			return rr, nil
		},
	}

	userRepositoryInterfaceMock := &moq_repository.UserRepositoryInterfaceMock{
		FindInUIDFunc: func(ctx context.Context, f *firestore.Client, uid []string) ([]*model.User, error) {
			return users, nil
		},
	}

	g.App.UserRepository = userRepositoryInterfaceMock
	g.App.RelationshipRepository = relationshipRepositoryMock

	after := ""

	tests := []struct {
		name     string
		param    model.InputRelationships
		userSkip bool
		result   *model.Relationships
	}{
		{
			name: "共有メンバーを取得する",
			param: model.InputRelationships{
				First: 5,
				After: &after,
			},
			userSkip: false,
			result:   rrs,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, _ := g.GetRelationships(ctx, tt.param, tt.userSkip)
			diff := cmp.Diff(r, tt.result)
			if diff != "" {
				t.Errorf("differs: (-got +want)\n%s", diff)
			} else {
				assert.Equal(t, diff, "")
			}
		})
	}
}
