package database

import (
	"context"
	"time"
	"zee-mirror/internal/domain"
)

func (db *DB) LogAudit(ctx context.Context, entry domain.AuditEntry) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO audit_logs (action, actor_id, actor_name, resource, resource_id, details, ip_address, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, entry.Action, entry.ActorID, entry.ActorName, entry.Resource, entry.ResourceID, entry.Details, entry.IPAddress, time.Now())
	return err
}
