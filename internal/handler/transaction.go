package handler

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/service"
)

var transactionIDRegex = regexp.MustCompile(`^tan-[A-Za-z0-9]+$`)

type TransactionHandler struct {
	txnService *service.TransactionService
}

func NewTransactionHandler(txnService *service.TransactionService) *TransactionHandler {
	return &TransactionHandler{txnService: txnService}
}

func (h *TransactionHandler) Create(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	var req model.CreateTransactionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail
	if !req.Amount.IsPositive() {
		details = append(details, model.BadRequestDetail{Field: "amount", Message: "amount is required and must be positive", Type: "required"})
	}
	if req.Currency == "" {
		details = append(details, model.BadRequestDetail{Field: "currency", Message: "currency is required", Type: "required"})
	}
	if req.Type == "" {
		details = append(details, model.BadRequestDetail{Field: "type", Message: "type is required", Type: "required"})
	}

	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	txn, err := h.txnService.Create(requestingUserID, accountNumber, &req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the bank account details")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		case errors.Is(err, service.ErrInsufficientFunds):
			writeError(w, http.StatusUnprocessableEntity, "Insufficient funds to process transaction")
		case errors.Is(err, service.ErrInvalidTxnType),
			errors.Is(err, service.ErrInvalidCurrency),
			errors.Is(err, service.ErrInvalidAmount),
			errors.Is(err, service.ErrAmountExceedsMax),
			errors.Is(err, service.ErrBalanceExceedsMax):
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: fieldForTxnError(err), Message: err.Error(), Type: "validation"},
			})
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusCreated, txn)
}

func (h *TransactionHandler) List(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	txns, err := h.txnService.List(requestingUserID, accountNumber)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the transactions")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	if txns == nil {
		txns = []*model.Transaction{}
	}

	writeJSON(w, http.StatusOK, model.ListTransactionsResponse{Transactions: txns})
}

func (h *TransactionHandler) Get(w http.ResponseWriter, r *http.Request) {
	accountNumber := r.PathValue("accountNumber")
	transactionID := r.PathValue("transactionId")
	requestingUserID := getRequestingUserID(r)

	if !accountNumberRegex.MatchString(accountNumber) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "accountNumber", Message: "accountNumber must match format 01XXXXXX", Type: "pattern"},
		})
		return
	}

	if !transactionIDRegex.MatchString(transactionID) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "transactionId", Message: "transactionId must match format tan-<alphanumeric>", Type: "pattern"},
		})
		return
	}

	txn, err := h.txnService.Get(requestingUserID, accountNumber, transactionID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the transaction")
		case errors.Is(err, service.ErrAccountNotFound):
			writeError(w, http.StatusNotFound, "Bank account was not found")
		case errors.Is(err, service.ErrTransactionNotFound):
			writeError(w, http.StatusNotFound, "Transaction was not found")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusOK, txn)
}

func fieldForTxnError(err error) string {
	switch {
	case errors.Is(err, service.ErrInvalidTxnType):
		return "type"
	case errors.Is(err, service.ErrInvalidCurrency):
		return "currency"
	case errors.Is(err, service.ErrInvalidAmount), errors.Is(err, service.ErrAmountExceedsMax):
		return "amount"
	case errors.Is(err, service.ErrBalanceExceedsMax):
		return "amount"
	default:
		return "unknown"
	}
}
