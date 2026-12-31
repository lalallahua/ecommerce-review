package data

import (
	"context"
	"errors"
	kerr "github.com/go-kratos/kratos/v3/errors"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
	"github.com/lalallahua/ecommerce-review/review-service/internal/data/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

func (r *reviewRepo) SaveReview(ctx context.Context, v *biz.Review) error {
	row := model.ReviewInfo{ReviewID: v.ReviewID, OrderID: v.OrderID, UserID: v.UserID, StoreID: v.StoreID, Content: v.Content, Score: v.Score, ExpressScore: v.ExpressScore, ServiceScore: v.ServiceScore, PicInfo: v.PicInfo, VideoInfo: v.VideoInfo, Status: v.Status}
	if v.Anonymous {
		row.Anonymous = 1
	}
	if v.PicInfo != "" || v.VideoInfo != "" {
		row.HasMedia = 1
	}
	db := r.data.db.WithContext(ctx)
	var store model.Store
	err := db.Select("store_id").Where("store_id = ?", v.StoreID).Take(&store).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return kerr.NotFound("STORE_NOT_FOUND", "店铺不存在")
	}
	if err != nil {
		return err
	}
	err = db.Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return kerr.Conflict("ORDER_REVIEWED", "该订单已有评价")
	}
	return r.changed(err)
}

func transition(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return biz.ErrState
	}
	return nil
}

func (r *reviewRepo) AuditReview(ctx context.Context, p *biz.AuditReviewParam) error {
	res := r.data.db.WithContext(ctx).Model(&model.ReviewInfo{}).
		Where("review_id = ? AND status = ? AND delete_at IS NULL", p.ReviewID, biz.Pending).
		Updates(map[string]any{"status": p.Status, "op_user": p.OpUser, "op_reason": p.OpReason, "op_remarks": p.OpRemarks})
	return r.changed(transition(res))
}
func (r *reviewRepo) SaveReply(ctx context.Context, id int64, p *biz.ReplyReviewParam) error {
	return r.changed(r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.ReviewInfo{}).Where("review_id = ? AND store_id = ? AND status = ? AND has_reply = 0 AND delete_at IS NULL", p.ReviewID, p.StoreID, biz.Published).Update("has_reply", 1)
		if err := transition(res); err != nil {
			return err
		}
		return tx.Create(&model.ReviewReplyInfo{ReplyID: id, ReviewID: p.ReviewID, StoreID: p.StoreID, Content: p.Content, PicInfo: p.PicInfo, VideoInfo: p.VideoInfo}).Error
	}))
}
func (r *reviewRepo) AppealReview(ctx context.Context, a *biz.Appeal) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.ReviewInfo
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("review_id = ? AND store_id = ? AND status = ? AND delete_at IS NULL", a.ReviewID, a.StoreID, biz.Published).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.ErrState
		}
		if err != nil {
			return err
		}
		err = tx.Create(&model.ReviewAppealInfo{AppealID: a.AppealID, ReviewID: a.ReviewID, StoreID: a.StoreID, Status: a.Status, Reason: a.Reason, Content: a.Content, PicInfo: a.PicInfo, VideoInfo: a.VideoInfo}).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return kerr.Conflict("ALREADY_APPEALED", "该评价已提交申诉")
		}
		return err
	})
}

func (r *reviewRepo) AuditAppeal(ctx context.Context, p *biz.AuditAppealParam) error {
	err := r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.ReviewAppealInfo{}).Where("appeal_id = ? AND status = ?", p.AppealID, biz.Pending).
			Updates(map[string]any{"status": p.Status, "op_user": p.OpUser, "op_remarks": p.OpRemarks, "ext_json": gorm.Expr("JSON_OBJECT('audit_reason', ?)", p.OpReason)})
		if err := transition(res); err != nil {
			return err
		}
		if p.Status == biz.Rejected {
			return nil
		}
		reviewID := tx.Model(&model.ReviewAppealInfo{}).Select("review_id").Where("appeal_id = ?", p.AppealID)
		return transition(tx.Model(&model.ReviewInfo{}).Where("review_id = (?) AND status = ?", reviewID, biz.Published).Update("status", biz.Hidden))
	})
	return r.changed(err)
}

type reviewRow struct {
	model.ReviewInfo
	Reply string
}

func (v reviewRow) toBiz() *biz.Review {
	return &biz.Review{ReviewID: v.ReviewID, OrderID: v.OrderID, StoreID: v.StoreID, UserID: v.UserID, Content: v.Content, Score: v.Score, ExpressScore: v.ExpressScore, ServiceScore: v.ServiceScore, PicInfo: v.PicInfo, VideoInfo: v.VideoInfo, Status: v.Status, Anonymous: v.Anonymous == 1, Reply: v.Reply}
}
func (r *reviewRepo) reviews(ctx context.Context) *gorm.DB {
	return r.data.db.WithContext(ctx).Table("review_info AS r").
		Select("r.*, COALESCE(b.content,'') AS reply").
		Joins("LEFT JOIN review_reply_info b ON r.review_id=b.review_id AND b.delete_at IS NULL").
		Where("r.delete_at IS NULL")
}
func (r *reviewRepo) GetReviewByReviewID(ctx context.Context, id int64) (*biz.Review, error) {
	var v reviewRow
	err := r.reviews(ctx).Where("r.review_id = ?", id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.ErrMissingReview
	}
	return v.toBiz(), err
}

func (r *reviewRepo) queryReviews(ctx context.Context, p *biz.ListReviewsParam, ids []string) ([]*biz.Review, error) {
	q := r.reviews(ctx)
	if p.UserID != 0 {
		q = q.Where("r.user_id = ?", p.UserID)
	}
	if p.StoreID != 0 {
		q = q.Where("r.store_id = ?", p.StoreID)
	}
	if p.Status != 0 {
		q = q.Where("r.status = ?", p.Status)
	}
	if p.MinScore > 0 {
		q = q.Where("r.score >= ?", p.MinScore)
	}
	if p.MaxScore > 0 {
		q = q.Where("r.score <= ?", p.MaxScore)
	}
	if ids != nil {
		q = q.Where("r.review_id IN ?", ids)
	} else {
		q = q.Offset(int(p.Page-1) * int(p.Size))
		if p.Keyword != "" {
			q = q.Where("LOCATE(?,r.content)>0", p.Keyword)
		}
	}
	dir := " DESC"
	if strings.EqualFold(p.SortOrder, "asc") {
		dir = " ASC"
	}
	if p.SortBy == "score" {
		q = q.Order("r.score" + dir)
	}
	var rows []reviewRow
	err := q.Order("r.id" + dir).Limit(int(p.Size)).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*biz.Review, len(rows))
	for i, v := range rows {
		out[i] = v.toBiz()
	}
	return out, nil
}
func (r *reviewRepo) ListAppealsByStatus(ctx context.Context, status int32, offset, limit int) ([]*biz.Appeal, error) {
	var rows []model.ReviewAppealInfo
	err := r.data.db.WithContext(ctx).Where("status = ? AND delete_at IS NULL", status).Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	list := make([]*biz.Appeal, len(rows))
	for i, a := range rows {
		list[i] = &biz.Appeal{AppealID: a.AppealID, Status: a.Status, AppealReviewParam: biz.AppealReviewParam{ReviewID: a.ReviewID, StoreID: a.StoreID, Content: a.Content, Reason: a.Reason, PicInfo: a.PicInfo, VideoInfo: a.VideoInfo}}
	}
	return list, nil
}
