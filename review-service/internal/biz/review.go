package biz

import (
	"context"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/lalallahua/ecommerce-review/review-service/internal/client/ai"
	"github.com/lalallahua/ecommerce-review/review-service/pkg/snowflake"
	"log/slog"
	"strconv"
	"time"
)

const (
	Pending   int32 = 10
	Published int32 = 20
	Rejected  int32 = 30
	Hidden    int32 = 40
)

var ErrState = errors.Conflict("STATE_CONFLICT", "记录不存在或状态已变更")
var ErrMissingReview = errors.NotFound("REVIEW_NOT_FOUND", "评价不存在")

type Review struct {
	ReviewID, UserID, StoreID, OrderID        int64
	Score, ServiceScore, ExpressScore, Status int32
	Content, PicInfo, VideoInfo, Reply        string
	Anonymous                                 bool
}
type Appeal struct {
	AppealID int64
	Status   int32
	AppealReviewParam
}
type ReviewRepo interface {
	SaveReview(context.Context, *Review) error
	GetReviewByReviewID(context.Context, int64) (*Review, error)
	AuditReview(context.Context, *AuditReviewParam) error
	SaveReply(context.Context, int64, *ReplyReviewParam) error
	AppealReview(context.Context, *Appeal) error
	AuditAppeal(context.Context, *AuditAppealParam) error
	ListReviews(context.Context, *ListReviewsParam) ([]*Review, error)
	ListAppealsByStatus(context.Context, int32, int, int) ([]*Appeal, error)
	GetCacheStats() (int64, int64, int64, int64)
	ResetCacheStats()
}
type ReviewUsecase struct {
	repo ReviewRepo
	ai   *ai.AIClient
}

func NewReviewUsecase(repo ReviewRepo, client *ai.AIClient) *ReviewUsecase {
	return &ReviewUsecase{repo, client}
}

func (uc *ReviewUsecase) CreateReview(ctx context.Context, r *Review) (*Review, error) {
	u, err := RequireRole(ctx, Customer)
	if err != nil {
		return nil, err
	}
	r.UserID = u.UserID
	r.ReviewID = snowflake.GenID()
	r.Status = Pending
	if err = uc.repo.SaveReview(ctx, r); err != nil {
		return nil, err
	}
	if uc.ai.Enabled() {
		go uc.moderate(r.ReviewID, r.Content)
	}
	return r, nil
}

// AI 和人工审核共用条件更新，先提交的结论生效。
func (uc *ReviewUsecase) moderate(id int64, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	verdict, err := uc.ai.ModerateText(ctx, text)
	if err != nil {
		slog.Warn("自动审核失败，保留待审状态", "reviewID", id)
		return
	}
	var status int32
	switch verdict.Decision {
	case "approve":
		status = Published
	case "reject":
		if verdict.Reason == "" {
			return
		}
		status = Rejected
	default:
		return
	}
	err = uc.repo.AuditReview(ctx, &AuditReviewParam{ReviewID: id, Status: status, OpUser: "AI", OpReason: verdict.Reason})
	if err != nil && !errors.IsConflict(err) {
		slog.Error("自动审核写入失败", "reviewID", id, "error", err)
	}
}

func (uc *ReviewUsecase) GetReview(ctx context.Context, id int64) (*Review, error) {
	u, err := userFromContext(ctx)
	if err != nil {
		return nil, err
	}
	r, err := uc.repo.GetReviewByReviewID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.Role != Reviewer && r.UserID != u.UserID {
		if r.Status != Published || (u.Role == Merchant && r.StoreID != u.StoreID) {
			return nil, ErrForbidden
		}
		redact(r)
	}
	return r, nil
}

func redact(r *Review) {
	r.OrderID = 0
	if r.Anonymous {
		r.UserID = 0
	}
}

func (uc *ReviewUsecase) AuditReview(ctx context.Context, p *AuditReviewParam) error {
	u, err := RequireRole(ctx, Reviewer)
	if err != nil {
		return err
	}
	p.OpUser = strconv.FormatInt(u.UserID, 10)
	return uc.repo.AuditReview(ctx, p)
}
func (uc *ReviewUsecase) AuditAppeal(ctx context.Context, p *AuditAppealParam) error {
	u, err := RequireRole(ctx, Reviewer)
	if err != nil {
		return err
	}
	p.OpUser = strconv.FormatInt(u.UserID, 10)
	return uc.repo.AuditAppeal(ctx, p)
}
func ownStore(ctx context.Context, id int64) error {
	u, err := RequireRole(ctx, Merchant)
	if err != nil {
		return err
	}
	if u.StoreID != id {
		return ErrForbidden
	}
	return nil
}
func (uc *ReviewUsecase) ReplyReview(ctx context.Context, p *ReplyReviewParam) (int64, error) {
	if err := ownStore(ctx, p.StoreID); err != nil {
		return 0, err
	}
	id := snowflake.GenID()
	return id, uc.repo.SaveReply(ctx, id, p)
}
func (uc *ReviewUsecase) AppealReview(ctx context.Context, p *AppealReviewParam) (*Appeal, error) {
	if err := ownStore(ctx, p.StoreID); err != nil {
		return nil, err
	}
	a := &Appeal{AppealID: snowflake.GenID(), Status: Pending, AppealReviewParam: *p}
	return a, uc.repo.AppealReview(ctx, a)
}
func paging(page, size int32) (int32, int32) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	return page, min(size, 50)
}

func (uc *ReviewUsecase) ListReviews(ctx context.Context, p *ListReviewsParam) ([]*Review, error) {
	u, err := userFromContext(ctx)
	if err != nil {
		return nil, err
	}
	public := false
	switch u.Role {
	case Customer:
		if p.UserID != 0 && p.UserID != u.UserID {
			return nil, ErrForbidden
		}
		if p.UserID == 0 && p.StoreID > 0 {
			public = true
		} else {
			p.UserID = u.UserID
		}
	case Merchant:
		if p.StoreID != 0 && p.StoreID != u.StoreID {
			return nil, ErrForbidden
		}
		p.StoreID = u.StoreID
		public = true
	case Reviewer:
	default:
		return nil, ErrForbidden
	}
	if public {
		if p.UserID != 0 {
			return nil, ErrForbidden
		}
		p.Status = Published
	}
	p.Page, p.Size = paging(p.Page, p.Size)
	rows, err := uc.repo.ListReviews(ctx, p)
	if public {
		for _, r := range rows {
			redact(r)
		}
	}
	return rows, err
}
func (uc *ReviewUsecase) ListAppealsByStatus(ctx context.Context, status, page, size int32) ([]*Appeal, error) {
	if _, err := RequireRole(ctx, Reviewer); err != nil {
		return nil, err
	}
	page, size = paging(page, size)
	return uc.repo.ListAppealsByStatus(ctx, status, int(page-1)*int(size), int(size))
}
func (uc *ReviewUsecase) GetCacheStats() (int64, int64, int64, int64) { return uc.repo.GetCacheStats() }
func (uc *ReviewUsecase) ResetCacheStats()                            { uc.repo.ResetCacheStats() }
