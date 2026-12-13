package conversation

import (
	"context"
	"database/sql"
	"errors"

	"github.com/helalha7/whatsapp-middleware/internal/data"
)

type Store struct {
	DB *sql.DB
}

func (s *Store) Upsert(
	ctx context.Context,
	tenantID int64,
	customerWAID string,
	customerName string,
) (*Conversation, error) {
	query := `
		INSERT INTO conversations (tenant_id, customer_wa_id, customer_name)
		VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE customer_name = VALUES(customer_name)
	`
	_, err := s.DB.ExecContext(ctx, query, tenantID, customerWAID, customerName)
	if err != nil {
		if data.IsForeignKeyViolation(err) {
			return nil, data.ErrRecordNotFound
		}
		return nil, err
	}

	query = `
		SELECT id, tenant_id, customer_wa_id, customer_name, last_message_at, created_at
		FROM conversations
		WHERE tenant_id = ? AND customer_wa_id = ?
	`
	return scanConversation(s.DB.QueryRowContext(ctx, query, tenantID, customerWAID))
}

func (s *Store) Get(
	ctx context.Context,
	tenantID int64,
	conversationID int64,
) (*Conversation, error) {
	query := `
		SELECT id, tenant_id, customer_wa_id, customer_name, last_message_at, created_at
		FROM conversations
		WHERE tenant_id = ? AND id = ?
	`
	return scanConversation(s.DB.QueryRowContext(ctx, query, tenantID, conversationID))
}

func (s *Store) ListByTenant(
	ctx context.Context,
	tenantID int64,
	before *data.Cursor,
	limit int,
) ([]Summary, error) {
	query := `
		SELECT recent.id, recent.tenant_id, recent.customer_wa_id, recent.customer_name,
		       recent.last_message_at, recent.created_at,
		       (
		           SELECT LEFT(m.content, 160)
		           FROM messages AS m
		           WHERE m.conversation_id = recent.id
		           ORDER BY m.created_at DESC, m.id DESC
		           LIMIT 1
		       ) AS last_message_preview
		FROM (
		    SELECT id, tenant_id, customer_wa_id, customer_name, last_message_at, created_at,
		           COALESCE(last_message_at, created_at) AS activity_at
		    FROM conversations
		    WHERE tenant_id = ?
	`
	args := []any{tenantID}
	if before != nil {
		query += `
		    AND (COALESCE(last_message_at, created_at) < ?
		         OR (COALESCE(last_message_at, created_at) = ? AND id < ?))
		`
		args = append(args, before.Timestamp, before.Timestamp, before.ID)
	}
	query += `
		    ORDER BY activity_at DESC, id DESC
		    LIMIT ?
		) AS recent
		ORDER BY recent.activity_at DESC, recent.id DESC
	`
	rows, err := s.DB.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	conversations := make([]Summary, 0)
	for rows.Next() {
		var conversation Summary
		if err := rows.Scan(
			&conversation.ID,
			&conversation.TenantID,
			&conversation.CustomerWAID,
			&conversation.CustomerName,
			&conversation.LastMessageAt,
			&conversation.CreatedAt,
			&conversation.LastMessagePreview,
		); err != nil {
			return nil, err
		}
		conversations = append(conversations, conversation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return conversations, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConversation(row scanner) (*Conversation, error) {
	var conversation Conversation
	err := row.Scan(
		&conversation.ID,
		&conversation.TenantID,
		&conversation.CustomerWAID,
		&conversation.CustomerName,
		&conversation.LastMessageAt,
		&conversation.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, data.ErrRecordNotFound
		}
		return nil, err
	}

	return &conversation, nil
}
