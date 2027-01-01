package graph_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/wheatandcat/memoir-backend/auth"
	"github.com/wheatandcat/memoir-backend/graph"
	"github.com/wheatandcat/memoir-backend/graph/model"
	"github.com/wheatandcat/memoir-backend/repository"
	moq_repository "github.com/wheatandcat/memoir-backend/repository/moq"
	moq_usecase_auth "github.com/wheatandcat/memoir-backend/usecase/auth/moq"
	ce "github.com/wheatandcat/memoir-backend/usecase/custom_error"
)

// ログイン済みユーザーが他人のデータへアクセスできないことを、Firestoreエミュレータと実際のリゾルバで確認する

var securityDate = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

type securityEnv struct {
	*graph.Resolver
	t *testing.T
}

func newSecurityEnv(t *testing.T, userIDs ...string) *securityEnv {
	t.Helper()
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("FIRESTORE_EMULATOR_HOSTが未設定のためスキップ")
	}

	ctx := context.Background()
	fc, err := firestore.NewClient(ctx, "demo-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fc.Close() })

	for _, id := range userIDs {
		u := repository.User{ID: id, FirebaseUID: "fb-" + id, DisplayName: id, CreatedAt: securityDate, UpdatedAt: securityDate}
		if _, err := fc.Collection("users").Doc(id).Set(ctx, u); err != nil {
			t.Fatal(err)
		}
	}

	return &securityEnv{
		Resolver: &graph.Resolver{
			FirestoreClient: fc,
			App:             graph.NewApplication(sdktrace.NewTracerProvider().Tracer("test")),
		},
		t: t,
	}
}

// loginAs Firebase認証済みのリクエストのcontextを作成する
func loginAs(userID string) context.Context {
	return context.WithValue(context.Background(), auth.UserCtxKey, &auth.User{FirebaseUID: "fb-" + userID})
}

// headerAs Useridヘッダーのみのリクエストのcontextを作成する
func headerAs(userID string) context.Context {
	return context.WithValue(context.Background(), auth.UserCtxKey, &auth.User{ID: userID})
}

func (e *securityEnv) createItem(userID string) string {
	e.t.Helper()
	i, err := e.Mutation().CreateItem(loginAs(userID), model.NewItem{Title: "secret", Date: securityDate, CategoryID: 1})
	if err != nil {
		e.t.Fatal(err)
	}
	return i.ID
}

// request fromからtoへ共有申請を送る
func (e *securityEnv) request(from, to string) {
	e.t.Helper()
	invite, err := e.Query().Invite(loginAs(to))
	if err != nil {
		e.t.Fatal(err)
	}
	if invite.Code == "" {
		if invite, err = e.Mutation().CreateInvite(loginAs(to)); err != nil {
			e.t.Fatal(err)
		}
	}
	if _, err := e.Mutation().CreateRelationshipRequest(loginAs(from), model.NewRelationshipRequest{Code: invite.Code}); err != nil {
		e.t.Fatal(err)
	}
}

// assertVisibleItems viewerから見えるアイテムの件数を確認する
func (e *securityEnv) assertVisibleItems(viewer string, want int) {
	e.t.Helper()
	after := ""
	r, err := e.Query().ItemsInPeriod(loginAs(viewer), model.InputItemsInPeriod{
		After: &after, First: 10, StartDate: securityDate, EndDate: securityDate,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if len(r.Edges) != want || r.TotalCount != want {
		e.t.Errorf("%sから見えるアイテム = %d件(totalCount=%d), want %d件", viewer, len(r.Edges), r.TotalCount, want)
	}
}

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	var re ce.RequestError
	if !errors.As(err, &re) || re.Code != want {
		t.Errorf("err = %v, want code %s", err, want)
	}
}

func TestSecurityItemOfOtherUser(t *testing.T) {
	e := newSecurityEnv(t, "victim", "attacker")
	id := e.createItem("victim")
	ctx := loginAs("attacker")

	if _, err := e.Query().Item(ctx, id); err == nil {
		t.Error("他人のアイテムを取得できてしまう")
	}
	title := "tampered"
	if _, err := e.Mutation().UpdateItem(ctx, model.UpdateItem{ID: id, Title: &title, Date: &securityDate}); err == nil {
		t.Error("他人のアイテムを更新できてしまう")
	}
	// Firestoreの削除は対象が無くてもエラーにならないため、残っていることを確認する
	_, _ = e.Mutation().DeleteItem(ctx, model.DeleteItem{ID: id})

	i, err := e.Query().Item(loginAs("victim"), id)
	if err != nil {
		t.Fatal(err)
	}
	if i.Title != "secret" {
		t.Errorf("Title = %q, want %q", i.Title, "secret")
	}
	e.assertVisibleItems("attacker", 0)
}

func TestSecurityCreateUserDoesNotOverwrite(t *testing.T) {
	e := newSecurityEnv(t, "victim")
	id := e.createItem("victim")

	_, err := e.Mutation().CreateUser(headerAs(""), model.NewUser{ID: "victim"})
	assertCode(t, err, ce.CodeAlreadyExists)

	if _, err := e.Query().Item(headerAs("victim"), id); err == nil {
		t.Error("Useridヘッダーだけで認証済みユーザーのアイテムを取得できてしまう")
	}
	if _, err := e.Query().User(loginAs("victim")); err != nil {
		t.Errorf("本人がログインできない: %v", err)
	}

	if _, err := e.Mutation().CreateUser(headerAs(""), model.NewUser{ID: uuid.NewString()}); err != nil {
		t.Errorf("新規ユーザーを作成できない: %v", err)
	}
}

func TestSecurityReacceptAfterUnshare(t *testing.T) {
	e := newSecurityEnv(t, "a", "b")
	e.createItem("a")
	m := e.Mutation()

	e.request("a", "b")
	if _, err := m.AcceptRelationshipRequest(loginAs("b"), "a"); err != nil {
		t.Fatal(err)
	}
	e.assertVisibleItems("b", 1)

	// 共有中に再申請した分も、解除すると無効になる
	e.request("a", "b")
	if _, err := m.DeleteRelationship(loginAs("a"), "b"); err != nil {
		t.Fatal(err)
	}
	_, err := m.AcceptRelationshipRequest(loginAs("b"), "a")
	assertCode(t, err, ce.CodeNotFound)
	e.assertVisibleItems("b", 0)

	// 改めて申請すれば再び共有できる
	e.request("a", "b")
	if _, err := m.AcceptRelationshipRequest(loginAs("b"), "a"); err != nil {
		t.Fatal(err)
	}
	e.assertVisibleItems("b", 1)
}

func TestSecurityAcceptOnlyPendingRequest(t *testing.T) {
	e := newSecurityEnv(t, "a", "b")
	e.createItem("a")
	m := e.Mutation()

	e.request("a", "b")

	// 申請した側は自分で承諾できない
	_, err := m.AcceptRelationshipRequest(loginAs("a"), "b")
	assertCode(t, err, ce.CodeNotFound)

	if _, err := m.NgRelationshipRequest(loginAs("b"), "a"); err != nil {
		t.Fatal(err)
	}
	_, err = m.AcceptRelationshipRequest(loginAs("b"), "a")
	assertCode(t, err, ce.CodeNotFound)
	e.assertVisibleItems("b", 0)
}

func TestSecurityMutualRequest(t *testing.T) {
	e := newSecurityEnv(t, "a", "b")
	e.createItem("a")

	e.request("a", "b")
	e.request("b", "a")
	if _, err := e.Mutation().AcceptRelationshipRequest(loginAs("b"), "a"); err != nil {
		t.Fatal(err)
	}
	e.assertVisibleItems("b", 1)

	// 相手側の申請も承諾済みになるため、あとから承諾できない
	_, err := e.Mutation().AcceptRelationshipRequest(loginAs("a"), "b")
	assertCode(t, err, ce.CodeNotFound)
}

func TestSecurityForgedRequestID(t *testing.T) {
	// victim_x → me2 の申請と victim → x_me2 の申請はドキュメントIDが衝突する
	e := newSecurityEnv(t, "victim", "victim_x", "me2", "x_me2")
	e.createItem("victim")
	e.request("victim_x", "me2")

	_, err := e.Mutation().AcceptRelationshipRequest(loginAs("x_me2"), "victim")
	assertCode(t, err, ce.CodeNotFound)
	_, err = e.Mutation().NgRelationshipRequest(loginAs("x_me2"), "victim")
	assertCode(t, err, ce.CodeNotFound)
	e.assertVisibleItems("x_me2", 0)
}

func TestCreateAuthUserReturnsError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	g := newGraph(ctx)
	g.App.UserRepository = &moq_repository.UserRepositoryInterfaceMock{
		ExistByFirebaseUIDFunc: func(_ __, _ ___, _ string) (bool, error) {
			return false, nil
		},
	}
	g.App.AuthUseCase = &moq_usecase_auth.UseCaseMock{
		CreateAuthUserFunc: func(_ __, _ ___, _ *model.NewAuthUser, _ *repository.User, _ *model.AuthUser) (string, error) {
			return "", ce.NewAlreadyExists("既に使用されているユーザーIDです")
		},
	}

	r, err := g.CreateAuthUser(ctx, &model.NewAuthUser{ID: "victim"})
	if r != nil {
		t.Errorf("result = %+v, want nil", r)
	}
	assertCode(t, err, ce.CodeAlreadyExists)
}
