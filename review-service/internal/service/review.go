package service

import (
	"context"

	pb "github.com/lalallahua/ecommerce-review/review-service/api/review/v1"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
)

type ReviewService struct {
	pb.UnimplementedReviewServer
	uc *biz.ReviewUsecase
}

func NewReviewService(uc *biz.ReviewUsecase) *ReviewService {
	return &ReviewService{uc: uc}
}

func info(v *biz.Review) *pb.ReviewInfo {
	return &pb.ReviewInfo{ReviewID: v.ReviewID, UserID: v.UserID, StoreID: v.StoreID, OrderID: v.OrderID, Score: v.Score, ServiceScore: v.ServiceScore, ExpressScore: v.ExpressScore, Content: v.Content, PicInfo: v.PicInfo, VideoInfo: v.VideoInfo, Status: v.Status, Reply: v.Reply, Anonymous: v.Anonymous}
}
func infos(rows []*biz.Review) []*pb.ReviewInfo {
	list := make([]*pb.ReviewInfo, len(rows))
	for i, v := range rows {
		list[i] = info(v)
	}
	return list
}
func (s *ReviewService) CreateReview(ctx context.Context, req *pb.CreateReviewRequest) (*pb.CreateReviewReply, error) {
	r, err := s.uc.CreateReview(ctx, &biz.Review{OrderID: req.OrderID, StoreID: req.StoreID, Score: req.Score, ServiceScore: req.ServiceScore, ExpressScore: req.ExpressScore, Content: req.Content, PicInfo: req.PicInfo, VideoInfo: req.VideoInfo, Anonymous: req.Anonymous})
	if err != nil {
		return nil, err
	}
	return &pb.CreateReviewReply{ReviewInfo: info(r)}, nil
}
func (s *ReviewService) GetReview(ctx context.Context, req *pb.GetReviewRequest) (*pb.GetReviewReply, error) {
	r, err := s.uc.GetReview(ctx, req.ReviewID)
	if err != nil {
		return nil, err
	}
	return &pb.GetReviewReply{ReviewInfo: info(r)}, nil
}

// AuditReview 审核评论
func (s *ReviewService) AuditReview(ctx context.Context, req *pb.AuditReviewRequest) (*pb.AuditReviewReply, error) {
	err := s.uc.AuditReview(ctx, &biz.AuditReviewParam{
		ReviewID:  req.ReviewID,
		Status:    req.Status,
		OpReason:  req.OpReason,
		OpRemarks: req.GetOpRemarks(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.AuditReviewReply{ReviewID: req.ReviewID, Status: req.Status}, nil
}

// ReplyReview 回复评论
func (s *ReviewService) ReplyReview(ctx context.Context, req *pb.ReplyReviewRequest) (*pb.ReplyReviewReply, error) {
	reply, err := s.uc.ReplyReview(ctx, &biz.ReplyReviewParam{
		ReviewID:  req.ReviewID,
		StoreID:   req.StoreID,
		Content:   req.Content,
		PicInfo:   req.PicInfo,
		VideoInfo: req.VideoInfo,
	})
	if err != nil {
		return nil, err
	}
	return &pb.ReplyReviewReply{ReplyID: reply}, nil
}

// AppealReview 申诉评论
func (s *ReviewService) AppealReview(ctx context.Context, req *pb.AppealReviewRequest) (*pb.AppealReviewReply, error) {
	review, err := s.uc.AppealReview(ctx, &biz.AppealReviewParam{
		ReviewID:  req.ReviewID,
		StoreID:   req.StoreID,
		Reason:    req.Reason,
		Content:   req.Content,
		PicInfo:   req.PicInfo,
		VideoInfo: req.VideoInfo,
	})
	if err != nil {
		return nil, err
	}
	return &pb.AppealReviewReply{AppealID: review.AppealID, Status: review.Status}, nil
}

// AuditAppeal 审核申诉
func (s *ReviewService) AuditAppeal(ctx context.Context, req *pb.AuditAppealRequest) (*pb.AuditAppealReply, error) {
	err := s.uc.AuditAppeal(ctx, &biz.AuditAppealParam{
		AppealID:  req.AppealID,
		Status:    req.Status,
		OpReason:  req.OpReason,
		OpRemarks: req.GetOpRemarks(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.AuditAppealReply{AppealID: req.AppealID, Status: req.Status}, nil
}

// ListReviewByStoreID 根据商家ID获取评论列表（分页）
func (s *ReviewService) ListReviewByStoreID(ctx context.Context, req *pb.ListReviewByStoreIDRequest) (*pb.ListReviewByStoreIDReply, error) {
	reviews, err := s.uc.ListReviews(ctx, &biz.ListReviewsParam{StoreID: req.StoreID, Page: req.Page, Size: req.Size})
	if err != nil {
		return nil, err
	}
	return &pb.ListReviewByStoreIDReply{List: infos(reviews)}, nil
}

// ListReviewByUserID 根据用户ID获取评论列表（分页）
func (s *ReviewService) ListReviewByUserID(ctx context.Context, req *pb.ListReviewByUserIDRequest) (*pb.ListReviewByUserIDReply, error) {
	reviews, err := s.uc.ListReviews(ctx, &biz.ListReviewsParam{UserID: req.UserID, Page: req.Page, Size: req.Size})
	if err != nil {
		return nil, err
	}
	return &pb.ListReviewByUserIDReply{List: infos(reviews)}, nil
}

// ListReviewsByStatus retrieves a list of reviews by status with pagination.
func (s *ReviewService) ListReviewsByStatus(ctx context.Context, req *pb.ListReviewsByStatusRequest) (*pb.ListReviewByUserIDReply, error) {
	if _, err := biz.RequireRole(ctx, biz.Reviewer); err != nil {
		return nil, err
	}
	reviews, err := s.uc.ListReviews(ctx, &biz.ListReviewsParam{Status: req.Status, Page: req.Page, Size: req.Size})
	if err != nil {
		return nil, err
	}
	return &pb.ListReviewByUserIDReply{List: infos(reviews)}, nil
}

// ListReviews provides a general list with filters and sorting
func (s *ReviewService) ListReviews(ctx context.Context, req *pb.ListReviewsRequest) (*pb.ListReviewByUserIDReply, error) {
	in := &biz.ListReviewsParam{
		UserID:   req.UserID,
		StoreID:  req.StoreID,
		Status:   req.Status,
		MinScore: req.MinScore,
		MaxScore: req.MaxScore,
		Keyword:  req.Keyword,
		Page:     req.Page,
		Size:     req.Size,
	}
	switch req.SortBy {
	case pb.ReviewSortBy_SORT_BY_SCORE:
		in.SortBy = "score"

	default:
		in.SortBy = "create_at"
	}
	if req.SortOrder == pb.SortOrder_ASC {
		in.SortOrder = "asc"
	} else {
		in.SortOrder = "desc"
	}

	reviews, err := s.uc.ListReviews(ctx, in)
	if err != nil {
		return nil, err
	}

	return &pb.ListReviewByUserIDReply{List: infos(reviews)}, nil
}

// ListAppealsByStatus retrieves a list of appeals by status with pagination.
func (s *ReviewService) ListAppealsByStatus(ctx context.Context, req *pb.ListAppealsByStatusRequest) (*pb.ListAppealsByStatusReply, error) {
	appeals, err := s.uc.ListAppealsByStatus(ctx, req.Status, req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	list := make([]*pb.AppealInfo, 0, len(appeals))
	for _, a := range appeals {
		list = append(list, &pb.AppealInfo{
			AppealID:  a.AppealID,
			ReviewID:  a.ReviewID,
			StoreID:   a.StoreID,
			Status:    a.Status,
			Reason:    a.Reason,
			Content:   a.Content,
			PicInfo:   a.PicInfo,
			VideoInfo: a.VideoInfo,
		})
	}
	return &pb.ListAppealsByStatusReply{List: list}, nil
}

// GetCacheStats 获取缓存统计信息
func (s *ReviewService) GetCacheStats(ctx context.Context, req *pb.GetCacheStatsRequest) (*pb.GetCacheStatsReply, error) {
	if _, err := biz.RequireRole(ctx, biz.Reviewer); err != nil {
		return nil, err
	}
	localHits, redisHits, mysqlHits, totalReqs := s.uc.GetCacheStats()

	var localHitRate, redisHitRate, totalHitRate float64
	if totalReqs > 0 {
		localHitRate = float64(localHits) / float64(totalReqs) * 100
		redisHitRate = float64(redisHits) / float64(totalReqs) * 100
		totalHitRate = float64(localHits+redisHits) / float64(totalReqs) * 100
	}

	return &pb.GetCacheStatsReply{
		Stats: &pb.CacheStats{
			LocalHits:    localHits,
			RedisHits:    redisHits,
			MysqlHits:    mysqlHits,
			TotalReqs:    totalReqs,
			LocalHitRate: localHitRate,
			RedisHitRate: redisHitRate,
			TotalHitRate: totalHitRate,
		},
	}, nil
}

// ResetCacheStats 重置缓存统计
func (s *ReviewService) ResetCacheStats(ctx context.Context, req *pb.ResetCacheStatsRequest) (*pb.ResetCacheStatsReply, error) {
	if _, err := biz.RequireRole(ctx, biz.Reviewer); err != nil {
		return nil, err
	}
	s.uc.ResetCacheStats()
	return &pb.ResetCacheStatsReply{
		Success: true,
		Message: "缓存统计已重置",
	}, nil
}
