package service

import (
	"errors"
	"sort"
	"time"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/store"
)

type AccountService struct {
	userStore        *store.UserStore
	accountStore     *store.AccountStore
	transactionStore *store.TransactionStore
}

func NewAccountService(userStore *store.UserStore, accountStore *store.AccountStore, transactionStore *store.TransactionStore) *AccountService {
	return &AccountService{
		userStore:        userStore,
		accountStore:     accountStore,
		transactionStore: transactionStore,
	}
}

var (
	ErrAccountNotFound     = errors.New("bank account not found")
	ErrInvalidAccountType  = errors.New("accountType must be 'personal'")
	ErrAccountLimitReached = errors.New("account number range exhausted")
	ErrAccountHasBalance   = errors.New("bank account cannot be deleted while balance is non-zero")
)

func (s *AccountService) Create(ownerUserID string, req *model.CreateAccountRequest) (*model.Account, error) {
	stateMu.Lock()
	defer stateMu.Unlock()

	if _, ok := s.userStore.Get(ownerUserID); !ok {
		return nil, ErrUserNotFound
	}

	if req.AccountType != "personal" {
		return nil, ErrInvalidAccountType
	}

	accountNumber, err := s.accountStore.NextAccountNumberChecked()
	if err != nil {
		if errors.Is(err, store.ErrAccountNumbersExhausted) {
			return nil, ErrAccountLimitReached
		}
		return nil, err
	}

	now := time.Now().UTC()
	account := &model.Account{
		AccountNumber:    accountNumber,
		SortCode:         "10-10-10",
		Name:             req.Name,
		AccountType:      req.AccountType,
		Balance:          0,
		Currency:         "GBP",
		OwnerUserID:      ownerUserID,
		CreatedTimestamp: now,
		UpdatedTimestamp: now,
	}

	s.accountStore.Create(account)
	return account, nil
}

func (s *AccountService) List(ownerUserID string) []*model.Account {
	accounts := s.accountStore.ListByUserID(ownerUserID)
	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].AccountNumber < accounts[j].AccountNumber
	})
	return accounts
}

func (s *AccountService) Get(requestingUserID, accountNumber string) (*model.Account, error) {
	account, ok := s.accountStore.Get(accountNumber)
	if !ok {
		return nil, ErrAccountNotFound
	}

	if account.OwnerUserID != requestingUserID {
		return nil, ErrForbidden
	}

	return account, nil
}

func (s *AccountService) Update(requestingUserID, accountNumber string, req *model.UpdateAccountRequest) (*model.Account, error) {
	var result *model.Account
	err := s.accountStore.WithLock(accountNumber, func(account *model.Account) error {
		if account.OwnerUserID != requestingUserID {
			return ErrForbidden
		}

		if req.Name != nil {
			account.Name = *req.Name
		}
		if req.AccountType != nil {
			if *req.AccountType != "personal" {
				return ErrInvalidAccountType
			}
			account.AccountType = *req.AccountType
		}
		account.UpdatedTimestamp = time.Now().UTC()
		accountCopy := *account
		result = &accountCopy
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrAccountNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return result, nil
}

func (s *AccountService) Delete(requestingUserID, accountNumber string) error {
	stateMu.Lock()
	defer stateMu.Unlock()

	account, ok := s.accountStore.Get(accountNumber)
	if !ok {
		return ErrAccountNotFound
	}

	if account.OwnerUserID != requestingUserID {
		return ErrForbidden
	}
	if account.Balance != 0 {
		return ErrAccountHasBalance
	}

	s.transactionStore.DeleteByAccount(accountNumber)
	s.accountStore.Delete(accountNumber)
	return nil
}
