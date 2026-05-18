package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/eaglebank/internal/middleware"
	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/service"
	"github.com/golang-jwt/jwt/v5"
)

type AuthHandler struct {
	userService *service.UserService
	jwtSecret   string
}

func NewAuthHandler(userService *service.UserService, jwtSecret string) *AuthHandler {
	return &AuthHandler{
		userService: userService,
		jwtSecret:   jwtSecret,
	}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail
	if req.Email == "" {
		details = append(details, model.BadRequestDetail{Field: "email", Message: "email is required", Type: "required"})
	} else if !emailRegex.MatchString(req.Email) {
		details = append(details, model.BadRequestDetail{Field: "email", Message: "invalid email format", Type: "format"})
	}
	if req.Password == "" {
		details = append(details, model.BadRequestDetail{Field: "password", Message: "password is required", Type: "required"})
	} else if len(req.Password) > service.MaxPasswordBytes {
		details = append(details, model.BadRequestDetail{Field: "password", Message: "password must be at most 72 bytes", Type: "maxLength"})
	}

	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	user, err := h.userService.Authenticate(req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "Invalid email or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": user.ID,
		"iat": time.Now().UTC().Unix(),
		"exp": time.Now().UTC().Add(24 * time.Hour).Unix(),
	})

	tokenString, err := token.SignedString([]byte(h.jwtSecret))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		return
	}

	writeJSON(w, http.StatusOK, model.TokenResponse{Token: tokenString})
}

func getRequestingUserID(r *http.Request) string {
	return middleware.GetUserIDFromContext(r.Context())
}
