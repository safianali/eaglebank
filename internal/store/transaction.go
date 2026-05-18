package store

import (
	"sync"

	"github.com/eaglebank/internal/model"
)

type TransactionStore struct {
	mu           sync.RWMutex
	transactions map[string]map[string]*model.Transaction
}

func NewTransactionStore() *TransactionStore {
	return &TransactionStore{
		transactions: make(map[string]map[string]*model.Transaction),
	}
}

func (s *TransactionStore) Create(txn *model.Transaction) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.transactions[txn.AccountNumber]; !ok {
		s.transactions[txn.AccountNumber] = make(map[string]*model.Transaction)
	}
	s.transactions[txn.AccountNumber][txn.ID] = cloneTransaction(txn)
}

func (s *TransactionStore) Exists(accountNumber, transactionID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	acctTxns, ok := s.transactions[accountNumber]
	if !ok {
		return false
	}
	_, ok = acctTxns[transactionID]
	return ok
}

func (s *TransactionStore) Get(accountNumber, transactionID string) (*model.Transaction, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	acctTxns, ok := s.transactions[accountNumber]
	if !ok {
		return nil, false
	}
	txn, ok := acctTxns[transactionID]
	return cloneTransaction(txn), ok
}

func (s *TransactionStore) ListByAccount(accountNumber string) []*model.Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	acctTxns, ok := s.transactions[accountNumber]
	if !ok {
		return nil
	}
	result := make([]*model.Transaction, 0, len(acctTxns))
	for _, txn := range acctTxns {
		result = append(result, cloneTransaction(txn))
	}
	return result
}

func (s *TransactionStore) DeleteByAccount(accountNumber string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.transactions, accountNumber)
}

func cloneTransaction(txn *model.Transaction) *model.Transaction {
	if txn == nil {
		return nil
	}
	clone := *txn
	return &clone
}
