package handler

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/service"
)

var accountNumberRegex = regexp.MustCompile(`^01\d{6}$`)

type AccountHandler struct {
	accountService *service.AccountService
}

func NewAccountHandler(accountService *service.AccountService) *AccountHandler {
	return &AccountHandler{accountService: accountService}
}

func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	requestingUserID := getRequestingUserID(r)

	var req model.CreateAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail
	if strings.TrimSpace(req.Name) == "" {
		details = append(details, model.BadRequestDetail{Field: "name", Message: "name is required", Type: "required"})
	}
	if req.AccountType == "" {
		details = append(details, model.BadRequestDetail{Field: "accountType", Message: "accountType is required", Type: "required"})
	}

	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	account, err := h.accountService.Create(requestingUserID, &req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserNotFound):
			writeError(w, http.StatusUnauthorized, "Access token is missing or invalid")
			return
		case errors.Is(err, service.ErrInvalidAccountType):
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: "accountType", Message: "accountType must be 'personal'", Type: "enum"},
			})
			return
		case errors.Is(err, service.ErrAccountLimitReached):
			writeError(w, http.StatusInternalServerError, "Account number range exhausted")
			return
		}
		writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		return
	}

	writeJSON(w, http.StatusCreated, account)
}

func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	requestingUserID := getRequestingUserID(r)

	accounts := h.accountService.List(requestingUserID)
	if accounts == nil {
		accounts = []*model.Account{}
	}

	writeJSON(w, http.StatusOK, model.ListAccountsResponse{Accounts: accounts})
}

func (h *AccountHandler) Get(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	account, err := h.accountService.Get(requestingUserID, accountNumber)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the bank account details")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusOK, account)
}

func (h *AccountHandler) Update(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	var req model.UpdateAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail
	if req.Name == nil && req.AccountType == nil {
		details = append(details, model.BadRequestDetail{Field: "body", Message: "at least one field must be supplied", Type: "required"})
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		details = append(details, model.BadRequestDetail{Field: "name", Message: "name must not be empty", Type: "minLength"})
	}
	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	account, err := h.accountService.Update(requestingUserID, accountNumber, &req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to update the bank account details")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		case errors.Is(err, service.ErrInvalidAccountType):
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: "accountType", Message: "accountType must be 'personal'", Type: "enum"},
			})
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusOK, account)
}

func (h *AccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	err := h.accountService.Delete(requestingUserID, accountNumber)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to delete the bank account details")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		case errors.Is(err, service.ErrAccountHasBalance):
			writeError(w, http.StatusConflict, "Bank account cannot be deleted while balance is non-zero")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
