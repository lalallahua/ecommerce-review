package data

import (
	"context"
	"github.com/lalallahua/ecommerce-review/internal/reviewclient"
	"log/slog"

	"github.com/lalallahua/ecommerce-review/review-o/internal/biz"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
)

type operationRepo struct {
	data *Data
	log  *slog.Logger
}

func NewOperationRepo(data *Data, logger *slog.Logger) biz.OperationRepo {
	return &operationRepo{
		data: data,
		log:  logger,
	}
}

func (r *operationRepo) AuditReview(ctx context.Context, param *biz.AuditReviewParam) (int64, error) {

	ret, err := r.data.rc.AuditReview(reviewclient.Forward(ctx), &v1.AuditReviewRequest{
		ReviewID:  param.ReviewID,
		Status:    param.Status,
		OpUser:    param.OpUser,
		OpReason:  param.OpReason,
		OpRemarks: &param.OpRemarks,
	})

	if err != nil {
		return 0, err
	}
	return ret.ReviewID, nil
}

func (r *operationRepo) AuditAppeal(ctx context.Context, param *biz.AuditAppealParam) (int64, error) {

	ret, err := r.data.rc.AuditAppeal(reviewclient.Forward(ctx), &v1.AuditAppealRequest{
		AppealID:  param.AppealID,
		Status:    param.Status,
		OpUser:    param.OpUser,
		OpReason:  param.OpReason,
		OpRemarks: &param.OpRemarks,
	})

	if err != nil {
		return 0, err
	}
	return ret.AppealID, nil
}
