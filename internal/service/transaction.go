package service

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/store"
)

type TransactionService struct {
	transactionStore *store.TransactionStore
	accountStore     *store.AccountStore
}

func NewTransactionService(transactionStore *store.TransactionStore, accountStore *store.AccountStore) *TransactionService {
	return &TransactionService{
		transactionStore: transactionStore,
		accountStore:     accountStore,
	}
}

var (
	ErrInsufficientFunds   = errors.New("insufficient funds to process transaction")
	ErrInvalidTxnType      = errors.New("type must be 'deposit' or 'withdrawal'")
	ErrInvalidCurrency     = errors.New("currency must be 'GBP'")
	ErrAmountExceedsMax    = errors.New("amount exceeds maximum of 10000.00")
	ErrBalanceExceedsMax   = errors.New("deposit would exceed maximum balance of 10000.00")
	ErrInvalidAmount       = errors.New("amount must be a positive number with up to two decimal places")
	ErrTransactionNotFound = errors.New("transaction not found")
)

func (s *TransactionService) Create(requestingUserID, accountNumber string, req *model.CreateTransactionRequest) (*model.Transaction, error) {
	stateMu.Lock()
	defer stateMu.Unlock()

	var txn *model.Transaction
	err := s.accountStore.WithLock(accountNumber, func(account *model.Account) error {
		if account.OwnerUserID != requestingUserID {
			return ErrForbidden
		}

		if req.Currency != "GBP" {
			return ErrInvalidCurrency
		}

		if req.Type != "deposit" && req.Type != "withdrawal" {
			return ErrInvalidTxnType
		}

		if !req.Amount.IsPositive() {
			return ErrInvalidAmount
		}

		if req.Amount > model.MaxTransactionAmount {
			return ErrAmountExceedsMax
		}

		newBalance := account.Balance
		switch req.Type {
		case "deposit":
			newBalance = account.Balance + req.Amount
			if newBalance > model.MaxBalance {
				return ErrBalanceExceedsMax
			}
		case "withdrawal":
			if account.Balance < req.Amount {
				return ErrInsufficientFunds
			}
			newBalance = account.Balance - req.Amount
		}

		// Generate all fallible data before mutating the account so a late failure
		// cannot change a balance without a corresponding transaction record.
		txnID, err := s.generateTransactionID(accountNumber)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		account.Balance = newBalance
		account.UpdatedTimestamp = now
		txn = &model.Transaction{
			ID:               txnID,
			Amount:           req.Amount,
			Currency:         req.Currency,
			Type:             req.Type,
			Reference:        req.Reference,
			UserID:           requestingUserID,
			AccountNumber:    accountNumber,
			CreatedTimestamp: now,
		}

		s.transactionStore.Create(txn)
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrAccountNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return txn, nil
}

func (s *TransactionService) List(requestingUserID, accountNumber string) ([]*model.Transaction, error) {
	account, ok := s.accountStore.Get(accountNumber)
	if !ok {
		return nil, ErrAccountNotFound
	}

	if account.OwnerUserID != requestingUserID {
		return nil, ErrForbidden
	}

	txns := s.transactionStore.ListByAccount(accountNumber)
	sort.Slice(txns, func(i, j int) bool {
		if txns[i].CreatedTimestamp.Equal(txns[j].CreatedTimestamp) {
			return txns[i].ID < txns[j].ID
		}
		return txns[i].CreatedTimestamp.Before(txns[j].CreatedTimestamp)
	})
	return txns, nil
}

func (s *TransactionService) Get(requestingUserID, accountNumber, transactionID string) (*model.Transaction, error) {
	account, ok := s.accountStore.Get(accountNumber)
	if !ok {
		return nil, ErrAccountNotFound
	}

	if account.OwnerUserID != requestingUserID {
		return nil, ErrForbidden
	}

	txn, ok := s.transactionStore.Get(accountNumber, transactionID)
	if !ok {
		return nil, ErrTransactionNotFound
	}

	return txn, nil
}

func (s *TransactionService) generateTransactionID(accountNumber string) (string, error) {
	for i := 0; i < 10; i++ {
		id, err := generateID("tan-", 12)
		if err != nil {
			return "", err
		}
		if !s.transactionStore.Exists(accountNumber, id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("generating transaction ID: too many collisions")
}
