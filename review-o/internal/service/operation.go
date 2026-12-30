package service

import (
	"context"

	pb "github.com/lalallahua/ecommerce-review/review-o/api/operation/v1"
	"github.com/lalallahua/ecommerce-review/review-o/internal/biz"
)

type OperationService struct {
	pb.UnimplementedOperationServer
	uc *biz.OperationUsecase
}

func NewOperationService(uc *biz.OperationUsecase) *OperationService {
	return &OperationService{uc: uc}
}

// AuditReview 审核评论
func (s *OperationService) AuditReview(ctx context.Context, req *pb.AuditReviewRequest) (*pb.AuditReviewReply, error) {

	// 调用biz层
	var opRemarks string
	if req.OpRemarks != nil {
		opRemarks = *req.OpRemarks
	}
	reviewId, err := s.uc.AuditReview(ctx, &biz.AuditReviewParam{
		ReviewID:  req.ReviewID,
		Status:    req.Status,
		OpUser:    req.OpUser,
		OpReason:  req.OpReason,
		OpRemarks: opRemarks,
	})
	if err != nil {
		return nil, err
	}
	// 拼装返回值
	return &pb.AuditReviewReply{ReviewID: reviewId, Status: req.Status}, nil
}

// AuditAppeal 审核申诉
func (s *OperationService) AuditAppeal(ctx context.Context, req *pb.AuditAppealRequest) (*pb.AuditAppealReply, error) {

	// 调用biz层
	var opRemarks string
	if req.OpRemarks != nil {
		opRemarks = *req.OpRemarks
	}
	appealId, err := s.uc.AuditAppeal(ctx, &biz.AuditAppealParam{
		AppealID:  req.AppealID,
		Status:    req.Status,
		OpUser:    req.OpUser,
		OpReason:  req.OpReason,
		OpRemarks: opRemarks,
	})
	if err != nil {
		return nil, err
	}
	return &pb.AuditAppealReply{AppealID: appealId, Status: req.Status}, nil
}
