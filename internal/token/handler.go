package token

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/helalha7/whatsapp-middleware/internal/account"
	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
)

const (
	tokensPath    = "/v1/tokens"
	accountsPath  = "/v1/accounts"
	tokenLifetime = 8 * time.Hour
	dbTimeout     = 5 * time.Second
)

type tokenStore interface {
	IdentityStore
	Insert(ctx context.Context, token Token, verifiedPasswordHash string) error
	Delete(ctx context.Context, hash [sha256.Size]byte) error
}

type accountStore interface {
	GetByUsername(ctx context.Context, username string) (*account.Account, error)
}

type handler struct {
	tokens       tokenStore
	accounts     accountStore
	dummyAccount account.Account
}

func RegisterRoutes(
	mux *http.ServeMux,
	tokens tokenStore,
	accounts accountStore,
) error {
	h := &handler{
		tokens:   tokens,
		accounts: accounts,
	}
	// Match the bcrypt work for unknown usernames and incorrect passwords.
	if err := h.dummyAccount.SetPassword("unused dummy password"); err != nil {
		return err
	}

	mux.HandleFunc("POST "+tokensPath, h.Create)
	mux.HandleFunc("DELETE "+tokensPath+"/current", h.Delete)
	mux.Handle("GET "+accountsPath+"/me", Authenticate(tokens, http.HandlerFunc(h.GetMe)))
	return nil
}

func (h *handler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.ReadJSON(w, r, &input); err != nil {
		httpx.ErrorResponse(w, r, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()

	owner, err := h.accounts.GetByUsername(ctx, strings.TrimSpace(input.Username))
	found := err == nil
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		owner = &h.dummyAccount
	case err != nil:
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	matches, err := owner.PasswordMatches(input.Password)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}
	if !found || !matches {
		httpx.ErrorResponse(w, r, http.StatusUnauthorized, "invalid username or password")
		return
	}

	plaintext, token, err := New(owner.Username, tokenLifetime)
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}
	err = h.tokens.Insert(ctx, token, owner.PasswordHash)
	if errors.Is(err, data.ErrRecordNotFound) {
		httpx.ErrorResponse(w, r, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}

	response := httpx.Envelope{"token": plaintext, "expires_at": token.ExpiresAt}
	if err := httpx.WriteJSON(w, http.StatusCreated, response, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}

func (h *handler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	plaintext, ok := readBearerToken(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpx.ErrorResponse(w, r, http.StatusUnauthorized, "a bearer token is required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()

	if err := h.tokens.Delete(ctx, Hash(plaintext)); err != nil {
		httpx.ServerErrorResponse(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) GetMe(
	w http.ResponseWriter,
	r *http.Request,
) {
	identity, _ := IdentityFromContext(r.Context())
	response := httpx.Envelope{
		"username":  identity.Username,
		"role":      identity.Role,
		"tenant_id": identity.TenantID,
	}
	if err := httpx.WriteJSON(w, http.StatusOK, response, nil); err != nil {
		httpx.ServerErrorResponse(w, r, err)
	}
}
