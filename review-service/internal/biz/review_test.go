package biz

import (
	"context"
	"github.com/go-kratos/kratos/contrib/middleware/jwt/v3"
	"testing"
)

type stubRepo struct {
	ReviewRepo
	filter ListReviewsParam
	audit  AuditReviewParam
}

func (r *stubRepo) ListReviews(_ context.Context, p *ListReviewsParam) ([]*Review, error) {
	r.filter = *p
	return []*Review{{UserID: 9, OrderID: 88, Anonymous: true}}, nil
}
func (r *stubRepo) AuditReview(_ context.Context, p *AuditReviewParam) error {
	r.audit = *p
	return nil
}
func as(role string) context.Context {
	return jwt.NewContext(context.Background(), &Claims{UserID: 9, StoreID: 12, Role: role})
}
func TestVisibility(t *testing.T) {
	repo := new(stubRepo)
	uc := NewReviewUsecase(repo, nil)
	for _, tc := range []struct {
		role           string
		filter         ListReviewsParam
		denied, public bool
	}{
		{Merchant, ListReviewsParam{StoreID: 100}, true, false},
		{Merchant, ListReviewsParam{Status: Pending}, false, true},
		{Customer, ListReviewsParam{UserID: 12}, true, false},
		{Customer, ListReviewsParam{StoreID: 12}, false, true},
		{Customer, ListReviewsParam{}, false, false},
		{Reviewer, ListReviewsParam{}, false, false},
	} {
		rows, err := uc.ListReviews(as(tc.role), &tc.filter)
		if tc.denied {
			if err != ErrForbidden {
				t.Fatalf("%+v: %v", tc, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if tc.public {
			if repo.filter.Status != Published || repo.filter.StoreID != 12 || rows[0].UserID != 0 || rows[0].OrderID != 0 {
				t.Fatalf("privacy: %+v", tc)
			}
		} else if rows[0].UserID != 9 {
			t.Fatalf("missing author: %+v", tc)
		}
	}
}
func TestAuditUsesAuthenticatedReviewer(t *testing.T) {
	repo := new(stubRepo)
	uc := NewReviewUsecase(repo, nil)
	p := &AuditReviewParam{ReviewID: 5, Status: Rejected, OpUser: "forged"}
	if err := uc.AuditReview(as(Customer), p); err != ErrForbidden {
		t.Fatal(err)
	}
	if err := uc.AuditReview(as(Reviewer), p); err != nil {
		t.Fatal(err)
	}
	if repo.audit.OpUser != "9" || repo.audit.Status != Rejected {
		t.Fatal(repo.audit)
	}
}
func TestAccountScope(t *testing.T) {
	uc := NewUserUsecase(nil)
	if err := uc.Register(context.Background(), &User{Role: Reviewer}); err != ErrForbidden {
		t.Fatal(err)
	}
	if err := uc.DeleteUser(as(Customer), 10); err != ErrForbidden {
		t.Fatal(err)
	}
}
