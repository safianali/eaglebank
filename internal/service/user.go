package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// stateMu serializes cross-store in-memory mutations. It is a simple
// consistency mechanism for this take-home implementation, not the production
// concurrency model for high-volume money movement.
var stateMu sync.Mutex

// MaxPasswordBytes matches bcrypt's maximum effective password length.
const MaxPasswordBytes = 72

// dummyPasswordHash is used when an email does not exist so login timing does
// not trivially reveal whether an account is registered.
var dummyPasswordHash = mustGenerateDummyPasswordHash()

type UserService struct {
	userStore    *store.UserStore
	accountStore *store.AccountStore
}

func NewUserService(userStore *store.UserStore, accountStore *store.AccountStore) *UserService {
	return &UserService{
		userStore:    userStore,
		accountStore: accountStore,
	}
}

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrForbidden          = errors.New("access denied")
	ErrUserHasAccounts    = errors.New("cannot delete user with existing bank accounts")
	ErrEmailExists        = errors.New("email already exists")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidPassword    = errors.New("password must be at most 72 bytes")
)

func (s *UserService) Create(req *model.CreateUserRequest) (*model.User, error) {
	normalizedEmail := normalizeEmail(req.Email)
	if len(req.Password) > MaxPasswordBytes {
		return nil, ErrInvalidPassword
	}
	if _, ok := s.userStore.GetByEmail(normalizedEmail); ok {
		return nil, ErrEmailExists
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hashing password: %w", err)
	}

	var user *model.User
	for i := 0; i < 10; i++ {
		userID, err := generateID("usr-", 12)
		if err != nil {
			return nil, fmt.Errorf("generating user ID: %w", err)
		}

		now := time.Now().UTC()
		user = &model.User{
			ID:               userID,
			Name:             req.Name,
			Address:          req.Address,
			PhoneNumber:      req.PhoneNumber,
			Email:            normalizedEmail,
			Password:         string(hashedPassword),
			CreatedTimestamp: now,
			UpdatedTimestamp: now,
		}

		if err := s.userStore.CreateIfUnique(user); err != nil {
			switch {
			case errors.Is(err, store.ErrDuplicateEmail):
				return nil, ErrEmailExists
			case errors.Is(err, store.ErrDuplicateUserID):
				continue
			default:
				return nil, fmt.Errorf("creating user: %w", err)
			}
		}

		return user, nil
	}

	return nil, fmt.Errorf("creating user: too many ID collisions")
}

func (s *UserService) Get(requestingUserID, targetUserID string) (*model.User, error) {
	user, ok := s.userStore.Get(targetUserID)
	if !ok {
		return nil, ErrUserNotFound
	}

	if requestingUserID != targetUserID {
		return nil, ErrForbidden
	}
	return user, nil
}

func (s *UserService) Update(requestingUserID, targetUserID string, req *model.UpdateUserRequest) (*model.User, error) {
	var updated *model.User
	err := s.userStore.WithLock(targetUserID, func(user *model.User) error {
		if requestingUserID != targetUserID {
			return ErrForbidden
		}

		if req.Name != nil {
			user.Name = *req.Name
		}
		if req.Email != nil && normalizeEmail(*req.Email) != user.Email {
			normalizedEmail := normalizeEmail(*req.Email)
			if existing, _ := s.userStore.GetByEmailUnlocked(normalizedEmail); existing != nil {
				return ErrEmailExists
			}
			user.Email = normalizedEmail
		}
		if req.PhoneNumber != nil {
			user.PhoneNumber = *req.PhoneNumber
		}
		if req.Address != nil {
			user.Address = *req.Address
		}
		user.UpdatedTimestamp = time.Now().UTC()
		userCopy := *user
		updated = &userCopy
		return nil
	})
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return updated, nil
}

func (s *UserService) Delete(requestingUserID, targetUserID string) error {
	stateMu.Lock()
	defer stateMu.Unlock()

	user, ok := s.userStore.Get(targetUserID)
	if !ok {
		return ErrUserNotFound
	}

	if requestingUserID != targetUserID {
		return ErrForbidden
	}

	if s.accountStore.HasAccountsForUser(targetUserID) {
		return ErrUserHasAccounts
	}

	s.userStore.Delete(user.ID)
	return nil
}

func (s *UserService) Authenticate(email, password string) (*model.User, error) {
	user, ok := s.userStore.GetByEmail(normalizeEmail(email))
	if !ok {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
		return nil, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return user, nil
}

func (s *UserService) Exists(userID string) bool {
	_, ok := s.userStore.Get(userID)
	return ok
}

// mustGenerateDummyPasswordHash runs at startup so request handling can use a
// stable bcrypt hash for timing-equalization without paying generation cost.
func mustGenerateDummyPasswordHash() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(fmt.Sprintf("generating dummy bcrypt hash: %v", err))
	}
	return hash
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func generateID(prefix string, length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	maxRandomByte := 256 - (256 % len(charset))
	result := make([]byte, 0, length)
	b := make([]byte, length)
	for len(result) < length {
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		for _, n := range b {
			// Rejection sampling avoids the small modulo bias that would otherwise
			// come from mapping 256 byte values onto a 36-character alphabet.
			if int(n) >= maxRandomByte {
				continue
			}
			result = append(result, charset[int(n)%len(charset)])
			if len(result) == length {
				break
			}
		}
	}
	return prefix + string(result), nil
}
