package repository

import (
	"crypto/md5"
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/pkg/cache"

	"gorm.io/gorm"
)

const auditLogCacheTTL = 30 * time.Second

type AuditLogRepository struct {
	db *gorm.DB
}

func NewAuditLogRepository(db *gorm.DB) *AuditLogRepository {
	return &AuditLogRepository{db: db}
}

// Create records one admin action. Callers should treat a failure here as
// non-fatal to the underlying action (log and move on) — an audit log
// hiccup shouldn't block an admin from actually doing their job.
func (r *AuditLogRepository) Create(log *domain.AdminAuditLog) error {
	return r.db.Create(log).Error
}

// GetLogs returns a paginated, filtered list of audit log entries
// (newest first) plus the total matching count. Any filter left empty is
// not applied.
func (r *AuditLogRepository) GetLogs(adminID, action, targetType, targetID string, limit, offset int) ([]domain.AdminAuditLog, int64, error) {
	cacheKey := fmt.Sprintf("audit-logs:%x", md5.Sum([]byte(fmt.Sprintf("%s:%s:%s:%s:%d:%d", adminID, action, targetType, targetID, limit, offset))))
	type cached struct {
		Logs  []domain.AdminAuditLog
		Total int64
	}
	if v, ok := cache.Get[cached](cacheKey); ok {
		return v.Logs, v.Total, nil
	}

	base := r.db.Model(&domain.AdminAuditLog{})
	if adminID != "" {
		base = base.Where("admin_id = ?", adminID)
	}
	if action != "" {
		base = base.Where("action = ?", action)
	}
	if targetType != "" {
		base = base.Where("target_type = ?", targetType)
	}
	if targetID != "" {
		base = base.Where("target_id = ?", targetID)
	}

	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query := base.Session(&gorm.Session{}).Preload("Admin").Order("created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}

	var logs []domain.AdminAuditLog
	if err := query.Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	cache.Set(cacheKey, cached{Logs: logs, Total: total}, auditLogCacheTTL)
	return logs, total, nil
}
