package tenant

import (
	"errors"
	"net/http"

	"github.com/helalha7/whatsapp-middleware/internal/data"
	"github.com/helalha7/whatsapp-middleware/internal/httpx"
)

type tenantInput struct {
	Name               *string `json:"name"`
	WABAID             *string `json:"waba_id"`
	PhoneNumberID      *string `json:"phone_number_id"`
	DisplayPhoneNumber *string `json:"display_phone_number"`
	AccessToken        *string `json:"access_token"`
}

func (input tenantInput) applyTo(tenant *Tenant) {
	if input.Name != nil {
		tenant.Name = *input.Name
	}
	if input.WABAID != nil {
		tenant.WABAID = *input.WABAID
	}
	if input.PhoneNumberID != nil {
		tenant.PhoneNumberID = *input.PhoneNumberID
	}
	if input.DisplayPhoneNumber != nil {
		tenant.DisplayPhoneNumber = *input.DisplayPhoneNumber
	}
	if input.AccessToken != nil {
		tenant.AccessToken = *input.AccessToken
	}
}

func writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, data.ErrRecordNotFound):
		httpx.ResourceNotFoundResponse(w, r)
	case errors.Is(err, data.ErrDuplicateRecord):
		httpx.DuplicateRecordResponse(w, r)
	case errors.Is(err, data.ErrEditConflict):
		httpx.ErrorResponse(w, r, http.StatusConflict, "the tenant changed before the update could be saved")
	default:
		httpx.ServerErrorResponse(w, r, err)
	}
}
