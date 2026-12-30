package data

import (
	"context"
	"github.com/lalallahua/ecommerce-review/internal/reviewclient"
	"github.com/lalallahua/ecommerce-review/review-b/internal/biz"
	v1 "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
)

type businessRepo struct {
	data *Data
}

func NewBusinessRepo(data *Data) biz.BusinessRepo {
	return &businessRepo{data: data}
}

func (r *businessRepo) Reply(ctx context.Context, param *biz.ReplyParam) (int64, error) {

	ret, err := r.data.rc.ReplyReview(reviewclient.Forward(ctx), &v1.ReplyReviewRequest{
		ReviewID:  param.ReviewID,
		StoreID:   param.StoreID,
		Content:   param.Content,
		PicInfo:   param.PicInfo,
		VideoInfo: param.VideoInfo,
	})
	if err != nil {
		return 0, err
	}
	return ret.GetReplyID(), nil
}

func (r *businessRepo) AppealReview(ctx context.Context, param *biz.AppealReviewParam) (int64, error) {
	ret, err := r.data.rc.AppealReview(reviewclient.Forward(ctx), &v1.AppealReviewRequest{
		ReviewID:  param.ReviewID,
		StoreID:   param.StoreID,
		Reason:    param.Reason,
		Content:   param.Content,
		PicInfo:   param.PicInfo,
		VideoInfo: param.VideoInfo,
	})
	if err != nil {
		return 0, err
	}
	return ret.AppealID, nil
}
