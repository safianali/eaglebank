package store

import (
	"errors"
	"fmt"
	"sync"

	"github.com/eaglebank/internal/model"
)

var ErrAccountNotFound = errors.New("bank account not found")
var ErrAccountNumbersExhausted = errors.New("account numbers exhausted")

type AccountStore struct {
	mu       sync.RWMutex
	accounts map[string]*model.Account
	counter  int64
}

func NewAccountStore() *AccountStore {
	return &AccountStore{
		accounts: make(map[string]*model.Account),
	}
}

func (s *AccountStore) NextAccountNumber() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counter++
	return fmt.Sprintf("01%06d", s.counter)
}

func (s *AccountStore) NextAccountNumberChecked() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counter >= 999999 {
		return "", ErrAccountNumbersExhausted
	}
	s.counter++
	return fmt.Sprintf("01%06d", s.counter), nil
}

func (s *AccountStore) Create(account *model.Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[account.AccountNumber] = cloneAccount(account)
}

func (s *AccountStore) Get(accountNumber string) (*model.Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.accounts[accountNumber]
	return cloneAccount(a), ok
}

func (s *AccountStore) ListByUserID(userID string) []*model.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*model.Account
	for _, a := range s.accounts {
		if a.OwnerUserID == userID {
			result = append(result, cloneAccount(a))
		}
	}
	return result
}

func (s *AccountStore) Delete(accountNumber string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.accounts, accountNumber)
}

func (s *AccountStore) HasAccountsForUser(userID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.accounts {
		if a.OwnerUserID == userID {
			return true
		}
	}
	return false
}

func (s *AccountStore) WithLock(accountNumber string, fn func(*model.Account) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.accounts[accountNumber]
	if !ok {
		return ErrAccountNotFound
	}
	return fn(account)
}

func cloneAccount(account *model.Account) *model.Account {
	if account == nil {
		return nil
	}
	clone := *account
	return &clone
}
