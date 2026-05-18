package service_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/service"
	"github.com/eaglebank/internal/store"
)

func createServiceUser(t *testing.T, userSvc *service.UserService, suffix string) *model.User {
	t.Helper()
	user, err := userSvc.Create(&model.CreateUserRequest{
		Name:        "User " + suffix,
		Email:       fmt.Sprintf("user%s@example.com", suffix),
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 Test St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	})
	if err != nil {
		t.Fatalf("creating service user: %v", err)
	}
	return user
}

func TestCreateUser(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	req := &model.CreateUserRequest{
		Name:        "Test User",
		Email:       "test@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 Test St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	}

	user, err := svc.Create(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.ID == "" {
		t.Fatal("expected user ID")
	}
	if user.Password == "password123" {
		t.Fatal("password should be hashed")
	}
}

func TestCreateUserDuplicateEmail(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	req := &model.CreateUserRequest{
		Name:        "Test User",
		Email:       "test@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 Test St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	}

	_, err := svc.Create(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = svc.Create(req)
	if err != service.ErrEmailExists {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}
}

func TestAuthenticateUser(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	req := &model.CreateUserRequest{
		Name:        "Test User",
		Email:       "test@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 Test St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	}
	svc.Create(req)

	user, err := svc.Authenticate("test@example.com", "password123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Email != "test@example.com" {
		t.Fatalf("expected email test@example.com, got %s", user.Email)
	}
}

func TestAuthenticateInvalidPassword(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	req := &model.CreateUserRequest{
		Name:        "Test User",
		Email:       "test@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 Test St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	}
	svc.Create(req)

	_, err := svc.Authenticate("test@example.com", "wrongpassword")
	if err != service.ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestGetUserAuthorization(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	user, _ := svc.Create(&model.CreateUserRequest{
		Name:        "User A",
		Email:       "a@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 A St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	})

	_, err := svc.Get(user.ID, user.ID)
	if err != nil {
		t.Fatalf("should be able to fetch own user: %v", err)
	}

	_, err = svc.Get("usr-different", user.ID)
	if err != service.ErrForbidden {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	_, err = svc.Get(user.ID, "usr-nonexistent")
	if err != service.ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestUpdateUserEmailUniqueness(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	svc := service.NewUserService(userStore, accountStore)

	_, _ = svc.Create(&model.CreateUserRequest{
		Name:        "User A",
		Email:       "a@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 A St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	})

	user2, _ := svc.Create(&model.CreateUserRequest{
		Name:        "User B",
		Email:       "b@example.com",
		PhoneNumber: "+447700900002",
		Password:    "password123",
		Address:     model.Address{Line1: "2 B St", Town: "London", County: "GL", Postcode: "SW1A 2AA"},
	})

	newEmail := "a@example.com"
	_, err := svc.Update(user2.ID, user2.ID, &model.UpdateUserRequest{Email: &newEmail})
	if err != service.ErrEmailExists {
		t.Fatalf("expected ErrEmailExists when updating to duplicate email, got %v", err)
	}
}

func TestDeleteUserWithAccounts(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	acctSvc := service.NewAccountService(userStore, accountStore, transactionStore)

	user, _ := userSvc.Create(&model.CreateUserRequest{
		Name:        "User A",
		Email:       "a@example.com",
		PhoneNumber: "+447700900001",
		Password:    "password123",
		Address:     model.Address{Line1: "1 A St", Town: "London", County: "GL", Postcode: "SW1A 1AA"},
	})

	acctSvc.Create(user.ID, &model.CreateAccountRequest{Name: "Savings", AccountType: "personal"})

	err := userSvc.Delete(user.ID, user.ID)
	if err != service.ErrUserHasAccounts {
		t.Fatalf("expected ErrUserHasAccounts, got %v", err)
	}
}

func TestCreateAccount(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewAccountService(userStore, accountStore, transactionStore)
	user := createServiceUser(t, userSvc, "account")

	account, err := svc.Create(user.ID, &model.CreateAccountRequest{
		Name:        "Personal Account",
		AccountType: "personal",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if account.SortCode != "10-10-10" {
		t.Fatalf("expected sortCode 10-10-10, got %s", account.SortCode)
	}
	if account.Balance != 0 {
		t.Fatalf("expected balance 0, got %v", account.Balance)
	}
	if account.OwnerUserID != user.ID {
		t.Fatalf("expected owner %s, got %s", user.ID, account.OwnerUserID)
	}
}

func TestCreateAccountInvalidType(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewAccountService(userStore, accountStore, transactionStore)
	user := createServiceUser(t, userSvc, "invalidtype")

	_, err := svc.Create(user.ID, &model.CreateAccountRequest{
		Name:        "Business Account",
		AccountType: "business",
	})
	if err != service.ErrInvalidAccountType {
		t.Fatalf("expected ErrInvalidAccountType, got %v", err)
	}
}

func TestDeleteAccountRemovesTransactions(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	acctSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	txnSvc := service.NewTransactionService(transactionStore, accountStore)
	user := createServiceUser(t, userSvc, "deleteaccount")

	account, _ := acctSvc.Create(user.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})

	txn, _ := txnSvc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "deposit",
	})
	_, _ = txnSvc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "withdrawal",
	})

	err := acctSvc.Delete(user.ID, account.AccountNumber)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = txnSvc.Get(user.ID, account.AccountNumber, txn.ID)
	if err != service.ErrAccountNotFound {
		t.Fatalf("expected ErrAccountNotFound after account delete, got %v", err)
	}
}

func TestDeleteAccountWithBalanceRejected(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	acctSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	txnSvc := service.NewTransactionService(transactionStore, accountStore)
	user := createServiceUser(t, userSvc, "deleteaccountbalance")

	account, _ := acctSvc.Create(user.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})
	_, _ = txnSvc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "deposit",
	})

	err := acctSvc.Delete(user.ID, account.AccountNumber)
	if err != service.ErrAccountHasBalance {
		t.Fatalf("expected ErrAccountHasBalance, got %v", err)
	}
}

func TestDepositTransaction(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewTransactionService(transactionStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	user := createServiceUser(t, userSvc, "deposit")

	account, _ := accountSvc.Create(user.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})

	txn, err := svc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "deposit",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if txn.Type != "deposit" {
		t.Fatalf("expected type deposit, got %s", txn.Type)
	}

	updated, _ := accountStore.Get(account.AccountNumber)
	if updated.Balance != model.NewAmountFromFloat(100.00) {
		t.Fatalf("expected balance 100.00, got %v", updated.Balance)
	}
}

func TestWithdrawalInsufficientFunds(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewTransactionService(transactionStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	user := createServiceUser(t, userSvc, "withdrawinsufficient")

	account, _ := accountSvc.Create(user.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})

	_, err := svc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(50.00), Currency: "GBP", Type: "withdrawal",
	})
	if err != service.ErrInsufficientFunds {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
}

func TestDepositExceedsMaxBalance(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewTransactionService(transactionStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	user := createServiceUser(t, userSvc, "maxbalance")

	account, _ := accountSvc.Create(user.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})

	svc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(9500.00), Currency: "GBP", Type: "deposit",
	})

	_, err := svc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(1000.00), Currency: "GBP", Type: "deposit",
	})
	if err != service.ErrBalanceExceedsMax {
		t.Fatalf("expected ErrBalanceExceedsMax, got %v", err)
	}
}

func TestTransactionAuthorization(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewTransactionService(transactionStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	owner := createServiceUser(t, userSvc, "owner")
	other := createServiceUser(t, userSvc, "other")

	account, _ := accountSvc.Create(owner.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})

	_, err := svc.Create(other.ID, account.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "deposit",
	})
	if err != service.ErrForbidden {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestFetchTransactionWrongAccount(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	svc := service.NewTransactionService(transactionStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	owner := createServiceUser(t, userSvc, "wrongaccount")

	account1, _ := accountSvc.Create(owner.ID, &model.CreateAccountRequest{
		Name: "Savings", AccountType: "personal",
	})
	account2, _ := accountSvc.Create(owner.ID, &model.CreateAccountRequest{
		Name: "Checking", AccountType: "personal",
	})

	txn, _ := svc.Create(owner.ID, account1.AccountNumber, &model.CreateTransactionRequest{
		Amount: model.NewAmountFromFloat(100.00), Currency: "GBP", Type: "deposit",
	})

	_, err := svc.Get(owner.ID, account2.AccountNumber, txn.ID)
	if err != service.ErrTransactionNotFound {
		t.Fatalf("expected ErrTransactionNotFound, got %v", err)
	}
}

func TestAmountJSON(t *testing.T) {
	a := model.NewAmountFromFloat(100.50)
	b, err := a.MarshalJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(b) != "100.50" {
		t.Fatalf("expected 100.50, got %s", string(b))
	}

	a2 := model.NewAmountFromFloat(0.00)
	b2, err := a2.MarshalJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(b2) != "0.00" {
		t.Fatalf("expected 0.00, got %s", string(b2))
	}
}

func TestAmountUnmarshalRejectsMoreThanTwoDecimals(t *testing.T) {
	var a model.Amount
	err := a.UnmarshalJSON([]byte("10.999"))
	if err == nil {
		t.Fatal("expected error for amount with >2 decimal places")
	}
}

func TestAmountUnmarshalAcceptsTwoDecimals(t *testing.T) {
	var a model.Amount
	err := a.UnmarshalJSON([]byte("10.50"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a != model.Amount(1050) {
		t.Fatalf("expected 1050 cents, got %d", a)
	}
}

func TestAmountUnmarshalRejectsNearCentWithExtraDecimals(t *testing.T) {
	var a model.Amount
	err := a.UnmarshalJSON([]byte("10.0001"))
	if err == nil {
		t.Fatal("expected error for amount with extra decimal places")
	}
}

func TestUserStoreReturnsCopies(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	userSvc := service.NewUserService(userStore, accountStore)
	user := createServiceUser(t, userSvc, "copy")

	fetched, ok := userStore.Get(user.ID)
	if !ok {
		t.Fatal("expected user")
	}
	fetched.Name = "Mutated"

	fetchedAgain, ok := userStore.Get(user.ID)
	if !ok {
		t.Fatal("expected user")
	}
	if fetchedAgain.Name == "Mutated" {
		t.Fatal("expected store to return defensive copies")
	}
}

func TestConcurrentDepositsAreConsistent(t *testing.T) {
	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()
	userSvc := service.NewUserService(userStore, accountStore)
	accountSvc := service.NewAccountService(userStore, accountStore, transactionStore)
	txnSvc := service.NewTransactionService(transactionStore, accountStore)
	user := createServiceUser(t, userSvc, "concurrent")
	account, err := accountSvc.Create(user.ID, &model.CreateAccountRequest{Name: "Savings", AccountType: "personal"})
	if err != nil {
		t.Fatalf("creating account: %v", err)
	}

	const deposits = 25
	var wg sync.WaitGroup
	errCh := make(chan error, deposits)
	for i := 0; i < deposits; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := txnSvc.Create(user.ID, account.AccountNumber, &model.CreateTransactionRequest{
				Amount: model.NewAmountFromFloat(1.00), Currency: "GBP", Type: "deposit",
			})
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatalf("deposit failed: %v", err)
		}
	}

	updated, ok := accountStore.Get(account.AccountNumber)
	if !ok {
		t.Fatal("expected account")
	}
	if updated.Balance != model.NewAmountFromFloat(deposits) {
		t.Fatalf("expected balance %d.00, got %v", deposits, updated.Balance)
	}

	txns, err := txnSvc.List(user.ID, account.AccountNumber)
	if err != nil {
		t.Fatalf("listing transactions: %v", err)
	}
	if len(txns) != deposits {
		t.Fatalf("expected %d transactions, got %d", deposits, len(txns))
	}
}
