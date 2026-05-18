package handler

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/eaglebank/internal/model"
	"github.com/eaglebank/internal/service"
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
var phoneRegex = regexp.MustCompile(`^\+[1-9]\d{1,14}$`)
var userIDRegex = regexp.MustCompile(`^usr-[A-Za-z0-9]+$`)

type UserHandler struct {
	userService *service.UserService
}

func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail

	if strings.TrimSpace(req.Name) == "" {
		details = append(details, model.BadRequestDetail{Field: "name", Message: "name is required", Type: "required"})
	}
	if req.Email == "" {
		details = append(details, model.BadRequestDetail{Field: "email", Message: "email is required", Type: "required"})
	} else if !emailRegex.MatchString(req.Email) {
		details = append(details, model.BadRequestDetail{Field: "email", Message: "invalid email format", Type: "format"})
	}
	if req.PhoneNumber == "" {
		details = append(details, model.BadRequestDetail{Field: "phoneNumber", Message: "phoneNumber is required", Type: "required"})
	} else if !phoneRegex.MatchString(req.PhoneNumber) {
		details = append(details, model.BadRequestDetail{Field: "phoneNumber", Message: "invalid phone number format", Type: "format"})
	}
	if req.Password == "" {
		details = append(details, model.BadRequestDetail{Field: "password", Message: "password is required", Type: "required"})
	} else if len(req.Password) < 8 {
		details = append(details, model.BadRequestDetail{Field: "password", Message: "password must be at least 8 characters", Type: "minLength"})
	} else if len(req.Password) > service.MaxPasswordBytes {
		details = append(details, model.BadRequestDetail{Field: "password", Message: "password must be at most 72 bytes", Type: "maxLength"})
	}
	if strings.TrimSpace(req.Address.Line1) == "" {
		details = append(details, model.BadRequestDetail{Field: "address.line1", Message: "line1 is required", Type: "required"})
	}
	if strings.TrimSpace(req.Address.Town) == "" {
		details = append(details, model.BadRequestDetail{Field: "address.town", Message: "town is required", Type: "required"})
	}
	if strings.TrimSpace(req.Address.County) == "" {
		details = append(details, model.BadRequestDetail{Field: "address.county", Message: "county is required", Type: "required"})
	}
	if strings.TrimSpace(req.Address.Postcode) == "" {
		details = append(details, model.BadRequestDetail{Field: "address.postcode", Message: "postcode is required", Type: "required"})
	}

	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	user, err := h.userService.Create(&req)
	if err != nil {
		if errors.Is(err, service.ErrEmailExists) {
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: "email", Message: "email already exists", Type: "unique"},
			})
			return
		}
		if errors.Is(err, service.ErrInvalidPassword) {
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: "password", Message: "password must be at most 72 bytes", Type: "maxLength"},
			})
			return
		}
		writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

func (h *UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	requestingUserID := getRequestingUserID(r)

	if !userIDRegex.MatchString(userID) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "userId", Message: "userId must match format usr-<alphanumeric>", Type: "pattern"},
		})
		return
	}

	user, err := h.userService.Get(requestingUserID, userID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the user details")
		case errors.Is(err, service.ErrUserNotFound):
			writeError(w, http.StatusNotFound, "User was not found")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	requestingUserID := getRequestingUserID(r)

	if !userIDRegex.MatchString(userID) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "userId", Message: "userId must match format usr-<alphanumeric>", Type: "pattern"},
		})
		return
	}

	var req model.UpdateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var details []model.BadRequestDetail
	if req.Name == nil && req.Email == nil && req.PhoneNumber == nil && req.Address == nil {
		details = append(details, model.BadRequestDetail{Field: "body", Message: "at least one field must be supplied", Type: "required"})
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		details = append(details, model.BadRequestDetail{Field: "name", Message: "name must not be empty", Type: "minLength"})
	}
	if req.Email != nil && !emailRegex.MatchString(*req.Email) {
		details = append(details, model.BadRequestDetail{Field: "email", Message: "invalid email format", Type: "format"})
	}
	if req.PhoneNumber != nil && !phoneRegex.MatchString(*req.PhoneNumber) {
		details = append(details, model.BadRequestDetail{Field: "phoneNumber", Message: "invalid phone number format", Type: "format"})
	}
	if req.Address != nil {
		if strings.TrimSpace(req.Address.Line1) == "" {
			details = append(details, model.BadRequestDetail{Field: "address.line1", Message: "line1 is required", Type: "required"})
		}
		if strings.TrimSpace(req.Address.Town) == "" {
			details = append(details, model.BadRequestDetail{Field: "address.town", Message: "town is required", Type: "required"})
		}
		if strings.TrimSpace(req.Address.County) == "" {
			details = append(details, model.BadRequestDetail{Field: "address.county", Message: "county is required", Type: "required"})
		}
		if strings.TrimSpace(req.Address.Postcode) == "" {
			details = append(details, model.BadRequestDetail{Field: "address.postcode", Message: "postcode is required", Type: "required"})
		}
	}

	if len(details) > 0 {
		writeBadRequest(w, "Invalid details supplied", details)
		return
	}

	user, err := h.userService.Update(requestingUserID, userID, &req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the user details")
		case errors.Is(err, service.ErrUserNotFound):
			writeError(w, http.StatusNotFound, "User was not found")
		case errors.Is(err, service.ErrEmailExists):
			writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
				{Field: "email", Message: "email already exists", Type: "unique"},
			})
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	requestingUserID := getRequestingUserID(r)

	if !userIDRegex.MatchString(userID) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: "userId", Message: "userId must match format usr-<alphanumeric>", Type: "pattern"},
		})
		return
	}

	err := h.userService.Delete(requestingUserID, userID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "The user is not allowed to access the user details")
		case errors.Is(err, service.ErrUserNotFound):
			writeError(w, http.StatusNotFound, "User was not found")
		case errors.Is(err, service.ErrUserHasAccounts):
			writeError(w, http.StatusConflict, "A user cannot be deleted when they are associated with a bank account")
		default:
			writeError(w, http.StatusInternalServerError, "An unexpected error occurred")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
