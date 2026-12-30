package biz

import (
	"context"
	"log/slog"
)

type BusinessRepo interface {
	Reply(context.Context, *ReplyParam) (int64, error)
	AppealReview(context.Context, *AppealReviewParam) (int64, error)
}

type BusinessUsecase struct {
	repo BusinessRepo
	log  *slog.Logger
}

func NewBusinessUsecase(repo BusinessRepo, logger *slog.Logger) *BusinessUsecase {
	return &BusinessUsecase{
		repo: repo,
		log:  logger,
	}
}

// 创建回复, 在service中调用
func (uc *BusinessUsecase) CreateReply(ctx context.Context, param *ReplyParam) (int64, error) {

	return uc.repo.Reply(ctx, param)
}

// 申诉评论, 在service中调用
func (uc *BusinessUsecase) AppealReview(ctx context.Context, param *AppealReviewParam) (int64, error) {

	return uc.repo.AppealReview(ctx, param)
}
