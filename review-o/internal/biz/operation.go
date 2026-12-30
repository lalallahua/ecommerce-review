package biz

import (
	"context"

	"log/slog"
)

type OperationRepo interface {
	AuditReview(context.Context, *AuditReviewParam) (int64, error)
	AuditAppeal(context.Context, *AuditAppealParam) (int64, error)
}

type OperationUsecase struct {
	repo OperationRepo
	log  *slog.Logger
}

func NewOperationUsecase(repo OperationRepo, logger *slog.Logger) *OperationUsecase {
	return &OperationUsecase{
		repo: repo,
		log:  logger,
	}
}

// 审核评论, 在service中调用
func (uc *OperationUsecase) AuditReview(ctx context.Context, param *AuditReviewParam) (int64, error) {

	return uc.repo.AuditReview(ctx, param)
}

// 审核申诉, 在service中调用
func (uc *OperationUsecase) AuditAppeal(ctx context.Context, param *AuditAppealParam) (int64, error) {

	return uc.repo.AuditAppeal(ctx, param)
}
