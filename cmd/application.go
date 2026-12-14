package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/ai"
	"github.com/helalha7/whatsapp-middleware/internal/ai/classifier"
	"github.com/helalha7/whatsapp-middleware/internal/business"
	"github.com/helalha7/whatsapp-middleware/internal/conversation"
	"github.com/helalha7/whatsapp-middleware/internal/event"
	"github.com/helalha7/whatsapp-middleware/internal/listener"
	"github.com/helalha7/whatsapp-middleware/internal/message"
	"github.com/helalha7/whatsapp-middleware/internal/messaging"
	"github.com/helalha7/whatsapp-middleware/internal/queue"
	"github.com/helalha7/whatsapp-middleware/internal/sender"
	"github.com/helalha7/whatsapp-middleware/internal/service"
	"github.com/helalha7/whatsapp-middleware/internal/tenant"
	"github.com/helalha7/whatsapp-middleware/internal/token"
	"github.com/helalha7/whatsapp-middleware/internal/worker"
)

const (
	inboundQueueCapacity  = 100
	inboundWorkerCount    = 5
	inboundProcessTimeout = 15 * time.Second
	geminiProcessTimeout  = 45 * time.Second
)

type application struct {
	db             *sql.DB
	handler        http.Handler
	inboundQueue   *queue.Partitioned[event.InboundMessage]
	inboundWorkers []*worker.WorkerPool[event.InboundMessage]
}

func newApplication(cfg config) (*application, error) {
	db, err := connectDB(cfg.db.dsn)
	if err != nil {
		return nil, err
	}

	inboundQueue := queue.NewPartitioned(
		inboundWorkerCount,
		inboundQueueCapacity/inboundWorkerCount,
		func(message event.InboundMessage) string {
			// Keep ordering for a customer even if the tenant's WABA configuration changes.
			return message.CustomerWhatsAppID
		},
	)
	mux := http.NewServeMux()
	stores := newStores(db)
	var responder messaging.TextResponder
	processTimeout := inboundProcessTimeout
	if cfg.ai.geminiAPIKey != "" {
		gemini, err := ai.NewGeminiClient(context.Background(), cfg.ai.geminiAPIKey, cfg.ai.geminiModel)
		if err != nil {
			db.Close()
			return nil, err
		}
		responder = classifier.New(gemini)
		processTimeout = geminiProcessTimeout
		log.Println("Gemini intent preview replies enabled")
	}
	messageProcessor := messaging.NewProcessor(
		stores.tenants,
		stores.conversations,
		stores.chatSessions,
		stores.messages,
		sender.New(&http.Client{Timeout: 10 * time.Second}),
		cfg.ai.sessionIdleTimeout,
		responder,
	)

	listener.RegisterRoutes(
		mux,
		cfg.meta.verifyToken,
		cfg.meta.appSecret,
		stores.inboundReceipts,
		inboundQueue,
	)
	tenant.RegisterRoutes(mux, stores.tenants, stores.tokens)
	business.RegisterRoutes(mux, stores.businesses, stores.tokens)
	service.RegisterRoutes(mux, stores.services, stores.tokens)
	conversation.RegisterRoutes(mux, stores.conversations, stores.tokens)
	message.RegisterRoutes(mux, stores.messages, stores.conversations, stores.tokens)
	if err := token.RegisterRoutes(mux, stores.tokens, stores.accounts); err != nil {
		db.Close()
		return nil, err
	}

	inboundWorkers := make([]*worker.WorkerPool[event.InboundMessage], inboundWorkerCount)
	process := processInboundMessage(messageProcessor, processTimeout)
	for partition := range inboundWorkers {
		inboundWorkers[partition] = worker.NewPool(1, inboundQueue.Messages(partition), process)
	}

	return &application{
		db:             db,
		handler:        mux,
		inboundQueue:   inboundQueue,
		inboundWorkers: inboundWorkers,
	}, nil
}

func (app *application) run(ctx context.Context) error {
	for _, workers := range app.inboundWorkers {
		workers.Start(context.Background())
	}
	log.Println("started inbound message workers")

	err := Serve(ctx, app.handler)

	app.inboundQueue.Close()
	for _, workers := range app.inboundWorkers {
		workers.Wait()
	}
	log.Println("stopped inbound message workers")

	return err
}

func (app *application) close() {
	if err := app.db.Close(); err != nil {
		log.Printf("close database connection: %v", err)
	}
}

func processInboundMessage(processor *messaging.Processor, timeout time.Duration) func(event.InboundMessage) {
	return func(message event.InboundMessage) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if err := processor.Process(ctx, message); err != nil {
			log.Printf(
				"process inbound message id=%s waba_id=%s: %v",
				message.WhatsAppMessageID,
				message.BusinessAccountID,
				err,
			)
			return
		}

		log.Printf(
			"processed inbound message id=%s waba_id=%s type=%s",
			message.WhatsAppMessageID,
			message.BusinessAccountID,
			message.MessageType,
		)
	}
}
