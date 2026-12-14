package main

import (
	"database/sql"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/business"
	"github.com/helalha7/whatsapp-middleware/internal/chatsession"
	"github.com/helalha7/whatsapp-middleware/internal/conversation"
	"github.com/helalha7/whatsapp-middleware/internal/idempotency"
	"github.com/helalha7/whatsapp-middleware/internal/message"
	"github.com/helalha7/whatsapp-middleware/internal/service"
	"github.com/helalha7/whatsapp-middleware/internal/tenant"
	"github.com/helalha7/whatsapp-middleware/internal/token"
)

type stores struct {
	accounts        *account.Store
	tokens          *token.Store
	tenants         *tenant.Store
	businesses      *business.Store
	services        *service.Store
	conversations   *conversation.Store
	chatSessions    *chatsession.Store
	messages        *message.Store
	inboundReceipts *idempotency.Store
}

func newStores(db *sql.DB) *stores {
	return &stores{
		accounts:        &account.Store{DB: db},
		tokens:          &token.Store{DB: db},
		tenants:         &tenant.Store{DB: db},
		businesses:      &business.Store{DB: db},
		services:        &service.Store{DB: db},
		conversations:   &conversation.Store{DB: db},
		chatSessions:    &chatsession.Store{DB: db},
		messages:        &message.Store{DB: db},
		inboundReceipts: &idempotency.Store{DB: db},
	}
}
