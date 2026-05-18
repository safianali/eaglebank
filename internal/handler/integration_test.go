package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eaglebank/internal/handler"
	"github.com/eaglebank/internal/middleware"
	"github.com/eaglebank/internal/service"
	"github.com/eaglebank/internal/store"
	"github.com/golang-jwt/jwt/v5"
)

const testJWTSecret = "test-secret-key"

type testServer struct {
	server       *httptest.Server
	userService  *service.UserService
	accountStore *store.AccountStore
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()

	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()

	userService := service.NewUserService(userStore, accountStore)
	accountService := service.NewAccountService(userStore, accountStore, transactionStore)
	transactionService := service.NewTransactionService(transactionStore, accountStore)

	authHandler := handler.NewAuthHandler(userService, testJWTSecret)
	userHandler := handler.NewUserHandler(userService)
	accountHandler := handler.NewAccountHandler(accountService)
	txnHandler := handler.NewTransactionHandler(transactionService)

	authMW := middleware.JWTMiddleware(testJWTSecret, userService.Exists)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/users", userHandler.Create)
	mux.HandleFunc("POST /v1/auth/token", authHandler.Login)

	mux.HandleFunc("GET /v1/users/{userId}", authMW(http.HandlerFunc(userHandler.Get)).ServeHTTP)
	mux.HandleFunc("PATCH /v1/users/{userId}", authMW(http.HandlerFunc(userHandler.Update)).ServeHTTP)
	mux.HandleFunc("DELETE /v1/users/{userId}", authMW(http.HandlerFunc(userHandler.Delete)).ServeHTTP)

	mux.HandleFunc("POST /v1/accounts", authMW(http.HandlerFunc(accountHandler.Create)).ServeHTTP)
	mux.HandleFunc("GET /v1/accounts", authMW(http.HandlerFunc(accountHandler.List)).ServeHTTP)
	mux.HandleFunc("GET /v1/accounts/{accountNumber}", authMW(http.HandlerFunc(accountHandler.Get)).ServeHTTP)
	mux.HandleFunc("PATCH /v1/accounts/{accountNumber}", authMW(http.HandlerFunc(accountHandler.Update)).ServeHTTP)
	mux.HandleFunc("DELETE /v1/accounts/{accountNumber}", authMW(http.HandlerFunc(accountHandler.Delete)).ServeHTTP)

	mux.HandleFunc("POST /v1/accounts/{accountNumber}/transactions", authMW(http.HandlerFunc(txnHandler.Create)).ServeHTTP)
	mux.HandleFunc("GET /v1/accounts/{accountNumber}/transactions", authMW(http.HandlerFunc(txnHandler.List)).ServeHTTP)
	mux.HandleFunc("GET /v1/accounts/{accountNumber}/transactions/{transactionId}", authMW(http.HandlerFunc(txnHandler.Get)).ServeHTTP)

	return &testServer{
		server:       httptest.NewServer(mux),
		userService:  userService,
		accountStore: accountStore,
	}
}

func (ts *testServer) close() {
	ts.server.Close()
}

func (ts *testServer) url(path string) string {
	return ts.server.URL + path
}

func doRequest(t *testing.T, method, url string, body interface{}, token string) *http.Response {
	t.Helper()

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshalling body: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		t.Fatalf("creating request: %v", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("doing request: %v", err)
	}

	return resp
}

func doRawRequest(t *testing.T, method, url, body, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("creating raw request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("doing raw request: %v", err)
	}
	return resp
}

func createUser(t *testing.T, ts *testServer, suffix string) (map[string]interface{}, string) {
	t.Helper()

	email := fmt.Sprintf("user%s@example.com", suffix)
	body := map[string]interface{}{
		"name":        "Test User " + suffix,
		"email":       email,
		"phoneNumber": "+447700900001",
		"password":    "password123",
		"address": map[string]string{
			"line1":    "1 Test Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 1AA",
		},
	}

	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("creating user: status %d, body %s", resp.StatusCode, string(b))
	}

	var user map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&user)

	token := login(t, ts, email, "password123")
	return user, token
}

func login(t *testing.T, ts *testServer, email, password string) string {
	t.Helper()

	body := map[string]string{"email": email, "password": password}
	resp := doRequest(t, "POST", ts.url("/v1/auth/token"), body, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("login: status %d, body %s", resp.StatusCode, string(b))
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	return result["token"].(string)
}

func createAccount(t *testing.T, ts *testServer, token string) map[string]interface{} {
	t.Helper()

	body := map[string]string{"name": "Personal Account", "accountType": "personal"}
	resp := doRequest(t, "POST", ts.url("/v1/accounts"), body, token)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("creating account: status %d, body %s", resp.StatusCode, string(b))
	}

	var account map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&account)
	return account
}

func decodeBody(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	defer resp.Body.Close()
	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	return result
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	return string(b)
}

func TestCreateUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]interface{}{
		"name":        "Test User",
		"email":       "test@example.com",
		"phoneNumber": "+447700900001",
		"password":    "password123",
		"address": map[string]string{
			"line1":    "1 Test Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 1AA",
		},
	}

	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	user := decodeBody(t, resp)
	if user["id"] == nil || !strings.HasPrefix(user["id"].(string), "usr-") {
		t.Fatalf("expected user ID starting with usr-, got %v", user["id"])
	}
	if user["name"] != "Test User" {
		t.Fatalf("expected name 'Test User', got %v", user["name"])
	}
}

func TestCreateUserMissingFields(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]interface{}{"name": "Test User"}
	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestCreateUserShortPassword(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]interface{}{
		"name":        "Test User",
		"email":       "shortpw@example.com",
		"phoneNumber": "+447700900001",
		"password":    "short",
		"address": map[string]string{
			"line1":    "1 Test Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 1AA",
		},
	}
	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d", resp.StatusCode)
	}
	result := decodeBody(t, resp)
	details, ok := result["details"].([]interface{})
	if !ok || len(details) == 0 {
		t.Fatal("expected validation details for short password")
	}
}

func TestCreateUserLongPassword(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]interface{}{
		"name":        "Test User",
		"email":       "longpw@example.com",
		"phoneNumber": "+447700900001",
		"password":    strings.Repeat("a", service.MaxPasswordBytes+1),
		"address": map[string]string{
			"line1":    "1 Test Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 1AA",
		},
	}
	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for long password, got %d", resp.StatusCode)
	}
}

func TestLogin(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, _ = createUser(t, ts, "1")

	token := login(t, ts, "user1@example.com", "password123")
	if token == "" {
		t.Fatal("expected non-empty token")
	}
}

func TestLoginEmailIsCaseInsensitive(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, _ = createUser(t, ts, "1")

	token := login(t, ts, "USER1@EXAMPLE.COM", "password123")
	if token == "" {
		t.Fatal("expected non-empty token")
	}
}

func TestLoginInvalidEmailFormat(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]string{"email": "not-an-email", "password": "password123"}
	resp := doRequest(t, "POST", ts.url("/v1/auth/token"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, _ = createUser(t, ts, "1")

	body := map[string]string{"email": "user1@example.com", "password": "wrong"}
	resp := doRequest(t, "POST", ts.url("/v1/auth/token"), body, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
}

func TestAuthContentTypeIsJSON(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	resp := doRequest(t, "GET", ts.url("/v1/users/usr-test123"), nil, "")
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected Content-Type application/json, got %s", ct)
	}
}

func TestRejectsUnsupportedContentType(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	req, err := http.NewRequest("POST", ts.url("/v1/users"), strings.NewReader(`{"name":"Test User"}`))
	if err != nil {
		t.Fatalf("creating request: %v", err)
	}
	req.Header.Set("Content-Type", "text/plain")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("doing request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", resp.StatusCode)
	}
}

func TestFetchUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)

	resp := doRequest(t, "GET", ts.url("/v1/users/"+userID), nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	fetched := decodeBody(t, resp)
	if fetched["id"] != userID {
		t.Fatalf("expected user ID %s, got %v", userID, fetched["id"])
	}
}

func TestFetchAnotherUserForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user1, _ := createUser(t, ts, "1")
	_, token2 := createUser(t, ts, "2")

	resp := doRequest(t, "GET", ts.url("/v1/users/"+user1["id"].(string)), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestFetchNonExistentUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/users/usr-nonexistent"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestInvalidUserIdFormat(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/users/invalid-format"), nil, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid userId format, got %d", resp.StatusCode)
	}
}

func TestUpdateUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)

	body := map[string]interface{}{"name": "Updated Name"}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/"+userID), body, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	updated := decodeBody(t, resp)
	if updated["name"] != "Updated Name" {
		t.Fatalf("expected name 'Updated Name', got %v", updated["name"])
	}
}

func TestUpdateUserRejectsEmptyName(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	body := map[string]interface{}{"name": ""}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/"+user["id"].(string)), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestUpdateUserRejectsEmptyBody(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	body := map[string]interface{}{}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/"+user["id"].(string)), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestUpdateUserRejectsExplicitNull(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)

	resp := doRawRequest(t, "PATCH", ts.url("/v1/users/"+userID), `{"email":null}`, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for explicit null, got %d", resp.StatusCode)
	}
}

func TestUpdateUserEmailUniqueness(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, _ = createUser(t, ts, "1")
	user2, token2 := createUser(t, ts, "2")
	userID2 := user2["id"].(string)

	body := map[string]interface{}{"email": "user1@example.com"}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/"+userID2), body, token2)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate email on update, got %d", resp.StatusCode)
	}
}

func TestUpdateAnotherUserForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user1, _ := createUser(t, ts, "1")
	_, token2 := createUser(t, ts, "2")

	body := map[string]interface{}{"name": "Hacked"}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/"+user1["id"].(string)), body, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestUpdateNonExistentUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	body := map[string]interface{}{"name": "Updated"}
	resp := doRequest(t, "PATCH", ts.url("/v1/users/usr-nonexistent"), body, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestDeleteUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)

	resp := doRequest(t, "DELETE", ts.url("/v1/users/"+userID), nil, token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}

	resp = doRequest(t, "GET", ts.url("/v1/users/"+userID), nil, token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for stale token after delete, got %d", resp.StatusCode)
	}
}

func TestDeletedUserTokenCannotCreateAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)

	resp := doRequest(t, "DELETE", ts.url("/v1/users/"+userID), nil, token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	body := map[string]string{"name": "Personal Account", "accountType": "personal"}
	resp = doRequest(t, "POST", ts.url("/v1/accounts"), body, token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for deleted user's token, got %d", resp.StatusCode)
	}
}

func TestDeleteUserWithAccountConflict(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, token := createUser(t, ts, "1")
	userID := user["id"].(string)
	_ = createAccount(t, ts, token)

	resp := doRequest(t, "DELETE", ts.url("/v1/users/"+userID), nil, token)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestDeleteAnotherUserForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user1, _ := createUser(t, ts, "1")
	_, token2 := createUser(t, ts, "2")

	resp := doRequest(t, "DELETE", ts.url("/v1/users/"+user1["id"].(string)), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestDeleteNonExistentUser(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "DELETE", ts.url("/v1/users/usr-nonexistent"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestCreateAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)

	if account["accountNumber"] == nil {
		t.Fatal("expected account number")
	}
	if account["sortCode"] != "10-10-10" {
		t.Fatalf("expected sortCode 10-10-10, got %v", account["sortCode"])
	}
	if account["balance"] != 0.0 {
		t.Fatalf("expected balance 0, got %v", account["balance"])
	}
}

func TestCreateAccountMissingFields(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	body := map[string]string{}
	resp := doRequest(t, "POST", ts.url("/v1/accounts"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestInvalidAccountNumberFormat(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/INVALID"), nil, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid accountNumber format, got %d", resp.StatusCode)
	}
}

func TestListAccounts(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	_ = createAccount(t, ts, token)
	_ = createAccount(t, ts, token)

	resp := doRequest(t, "GET", ts.url("/v1/accounts"), nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	accounts := result["accounts"].([]interface{})
	if len(accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accounts))
	}
}

func TestFetchAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	resp := doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestFetchAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	_, token2 := createUser(t, ts, "2")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestFetchNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/01999999"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestUpdateAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]string{"name": "Updated Account"}
	resp := doRequest(t, "PATCH", ts.url("/v1/accounts/"+acctNum), body, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	updated := decodeBody(t, resp)
	if updated["name"] != "Updated Account" {
		t.Fatalf("expected name 'Updated Account', got %v", updated["name"])
	}
}

func TestUpdateAccountRejectsEmptyName(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]string{"name": ""}
	resp := doRequest(t, "PATCH", ts.url("/v1/accounts/"+acctNum), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestUpdateAccountRejectsEmptyBody(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]string{}
	resp := doRequest(t, "PATCH", ts.url("/v1/accounts/"+acctNum), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestDeleteAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	resp := doRequest(t, "DELETE", ts.url("/v1/accounts/"+acctNum), nil, token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", resp.StatusCode)
	}
}

func TestDeleteAccountRemovesTransactions(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), depositBody, token)
	txn := decodeBody(t, resp)
	txnID := txn["id"].(string)

	withdrawalBody := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "withdrawal",
	}
	resp = doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), withdrawalBody, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for balancing withdrawal, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doRequest(t, "DELETE", ts.url("/v1/accounts/"+acctNum), nil, token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions/"+txnID), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for transaction of deleted account, got %d", resp.StatusCode)
	}
}

func TestDeleteAccountWithBalanceRejected(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), depositBody, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doRequest(t, "DELETE", ts.url("/v1/accounts/"+acctNum), nil, token)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestDepositTransaction(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.50,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 201, got %d, body: %s", resp.StatusCode, string(b))
	}

	txn := decodeBody(t, resp)
	if txn["type"] != "deposit" {
		t.Fatalf("expected type deposit, got %v", txn["type"])
	}

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token)
	updated := decodeBody(t, resp)
	balance := updated["balance"].(float64)
	if balance != 100.50 {
		t.Fatalf("expected balance 100.50, got %f", balance)
	}
}

func TestWithdrawalTransaction(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   200.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), depositBody, token)
	resp.Body.Close()

	withdrawBody := map[string]interface{}{
		"amount":   50.00,
		"currency": "GBP",
		"type":     "withdrawal",
	}
	resp = doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), withdrawBody, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token)
	updated := decodeBody(t, resp)
	balance := updated["balance"].(float64)
	if balance != 150.00 {
		t.Fatalf("expected balance 150.00, got %f", balance)
	}
}

func TestWithdrawalInsufficientFunds(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "withdrawal",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", resp.StatusCode)
	}
}

func TestTransactionOnAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), depositBody, token1)
	resp.Body.Close()

	_, token2 := createUser(t, ts, "2")

	for _, txnType := range []string{"deposit", "withdrawal"} {
		body := map[string]interface{}{
			"amount":   10.00,
			"currency": "GBP",
			"type":     txnType,
		}
		resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token2)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for %s on another user's account, got %d", txnType, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestTransactionOnNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	for _, txnType := range []string{"deposit", "withdrawal"} {
		body := map[string]interface{}{
			"amount":   10.00,
			"currency": "GBP",
			"type":     txnType,
		}
		resp := doRequest(t, "POST", ts.url("/v1/accounts/01999999/transactions"), body, token)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 for %s on non-existent account, got %d", txnType, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestListTransactions(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	for i := 0; i < 3; i++ {
		body := map[string]interface{}{
			"amount":   10.00,
			"currency": "GBP",
			"type":     "deposit",
		}
		resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
		resp.Body.Close()
	}

	resp := doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions"), nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	txns := result["transactions"].([]interface{})
	if len(txns) != 3 {
		t.Fatalf("expected 3 transactions, got %d", len(txns))
	}
}

func TestFetchTransaction(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	txn := decodeBody(t, resp)
	txnID := txn["id"].(string)

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions/"+txnID), nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	fetched := decodeBody(t, resp)
	if fetched["id"] != txnID {
		t.Fatalf("expected txn ID %s, got %v", txnID, fetched["id"])
	}
}

func TestFetchNonExistentTransaction(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	resp := doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions/tan-nonexistent"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestDeleteAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	_, token2 := createUser(t, ts, "2")

	resp := doRequest(t, "DELETE", ts.url("/v1/accounts/"+acctNum), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestDeleteNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "DELETE", ts.url("/v1/accounts/01999999"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestTransactionMissingFields(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestTransactionInvalidAmount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   -10.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative amount, got %d", resp.StatusCode)
	}
}

func TestTransactionMoreThanTwoDecimals(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   10.999,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for amount with >2 decimal places, got %d", resp.StatusCode)
	}
}

func TestListTransactionsOnAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	_, token2 := createUser(t, ts, "2")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions"), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestFetchTransactionOnAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token1)
	txn := decodeBody(t, resp)
	txnID := txn["id"].(string)

	_, token2 := createUser(t, ts, "2")

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum+"/transactions/"+txnID), nil, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestFetchTransactionOnNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/01999999/transactions/tan-sometxn"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestCreateUserDuplicateEmail(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, _ = createUser(t, ts, "1")

	body := map[string]interface{}{
		"name":        "Another User",
		"email":       "user1@example.com",
		"phoneNumber": "+447700900002",
		"password":    "password123",
		"address": map[string]string{
			"line1":    "2 Other Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 2AA",
		},
	}

	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate email, got %d", resp.StatusCode)
	}
}

func TestInvalidJWTToken(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	resp := doRequest(t, "GET", ts.url("/v1/users/usr-someid"), nil, "invalid-token")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d", resp.StatusCode)
	}
}

func TestRejectsExpiredJWT(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, _ := createUser(t, ts, "1")
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": user["id"].(string),
		"exp": time.Now().UTC().Add(-time.Hour).Unix(),
	})
	tokenString, err := token.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	resp := doRequest(t, "GET", ts.url("/v1/accounts"), nil, tokenString)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d", resp.StatusCode)
	}
}

func TestRejectsJWTWithoutSubject(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"exp": time.Now().UTC().Add(time.Hour).Unix(),
	})
	tokenString, err := token.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	resp := doRequest(t, "GET", ts.url("/v1/accounts"), nil, tokenString)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for token without subject, got %d", resp.StatusCode)
	}
}

func TestRejectsUnexpectedJWTSigningMethod(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	user, _ := createUser(t, ts, "1")
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"sub": user["id"].(string),
		"iat": time.Now().UTC().Unix(),
		"exp": time.Now().UTC().Add(time.Hour).Unix(),
	})
	tokenString, err := token.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	resp := doRequest(t, "GET", ts.url("/v1/users/"+user["id"].(string)), nil, tokenString)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unexpected signing method, got %d", resp.StatusCode)
	}
}

func TestDepositExceedsMaxBalance(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   9500.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), depositBody, token)
	resp.Body.Close()

	overLimitBody := map[string]interface{}{
		"amount":   1000.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp = doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), overLimitBody, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for deposit exceeding max balance, got %d", resp.StatusCode)
	}
}

func TestInvalidTransactionCurrency(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.00,
		"currency": "USD",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid currency, got %d", resp.StatusCode)
	}
}

func TestInvalidTransactionType(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "transfer",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid type, got %d", resp.StatusCode)
	}
}

func TestFetchTransactionAgainstWrongAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account1 := createAccount(t, ts, token1)
	acctNum1 := account1["accountNumber"].(string)

	depositBody := map[string]interface{}{
		"amount":   100.00,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum1+"/transactions"), depositBody, token1)
	txn := decodeBody(t, resp)
	txnID := txn["id"].(string)

	account2 := createAccount(t, ts, token1)
	acctNum2 := account2["accountNumber"].(string)

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum2+"/transactions/"+txnID), nil, token1)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for transaction against wrong account, got %d", resp.StatusCode)
	}
}

func TestListTransactionsOnNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	resp := doRequest(t, "GET", ts.url("/v1/accounts/01999999/transactions"), nil, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestUpdateAnotherUsersAccountForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	account := createAccount(t, ts, token1)
	acctNum := account["accountNumber"].(string)

	_, token2 := createUser(t, ts, "2")

	body := map[string]string{"name": "Hacked Account"}
	resp := doRequest(t, "PATCH", ts.url("/v1/accounts/"+acctNum), body, token2)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestUpdateNonExistentAccount(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	body := map[string]string{"name": "Updated"}
	resp := doRequest(t, "PATCH", ts.url("/v1/accounts/01999999"), body, token)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestInvalidAccountType(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")

	body := map[string]string{"name": "Business Account", "accountType": "business"}
	resp := doRequest(t, "POST", ts.url("/v1/accounts"), body, token)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid account type, got %d", resp.StatusCode)
	}
}

func TestListAccountsReturnsOnlyOwnAccounts(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token1 := createUser(t, ts, "1")
	_ = createAccount(t, ts, token1)
	_ = createAccount(t, ts, token1)

	_, token2 := createUser(t, ts, "2")
	_ = createAccount(t, ts, token2)

	resp := doRequest(t, "GET", ts.url("/v1/accounts"), nil, token1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	accounts := result["accounts"].([]interface{})
	if len(accounts) != 2 {
		t.Fatalf("expected 2 accounts for user1, got %d", len(accounts))
	}
}

func TestTransactionWithReference(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":    50.00,
		"currency":  "GBP",
		"type":      "deposit",
		"reference": "Salary payment",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	txn := decodeBody(t, resp)
	if txn["reference"] != "Salary payment" {
		t.Fatalf("expected reference 'Salary payment', got %v", txn["reference"])
	}
}

func TestBalanceFormattedWithTwoDecimals(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	account := createAccount(t, ts, token)
	acctNum := account["accountNumber"].(string)

	body := map[string]interface{}{
		"amount":   100.50,
		"currency": "GBP",
		"type":     "deposit",
	}
	resp := doRequest(t, "POST", ts.url("/v1/accounts/"+acctNum+"/transactions"), body, token)
	resp.Body.Close()

	resp = doRequest(t, "GET", ts.url("/v1/accounts/"+acctNum), nil, token)
	raw := readBody(t, resp)
	if !strings.Contains(raw, "100.50") {
		t.Fatalf("expected balance formatted as 100.50, got %s", raw)
	}
}

func TestResponseBodyIsJSON(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	_, token := createUser(t, ts, "1")
	resp := doRequest(t, "GET", ts.url("/v1/accounts"), nil, token)
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected Content-Type application/json, got %s", ct)
	}
}

func TestUnauthenticatedAccess(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	endpoints := []struct {
		method string
		path   string
	}{
		{"GET", "/v1/users/usr-test123"},
		{"PATCH", "/v1/users/usr-test123"},
		{"DELETE", "/v1/users/usr-test123"},
		{"POST", "/v1/accounts"},
		{"GET", "/v1/accounts"},
		{"GET", "/v1/accounts/01000001"},
		{"POST", "/v1/accounts/01000001/transactions"},
		{"GET", "/v1/accounts/01000001/transactions"},
	}

	for _, ep := range endpoints {
		resp := doRequest(t, ep.method, ts.url(ep.path), nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: expected 401, got %d", ep.method, ep.path, resp.StatusCode)
		}
	}
}

func TestDisallowUnknownFields(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := map[string]interface{}{
		"name":         "Test User",
		"email":        "unknown@example.com",
		"phoneNumber":  "+447700900001",
		"password":     "password123",
		"unknownField": "oops",
		"address": map[string]string{
			"line1":    "1 Test Street",
			"town":     "London",
			"county":   "Greater London",
			"postcode": "SW1A 1AA",
		},
	}
	resp := doRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", resp.StatusCode)
	}
}

func TestMalformedJSONReturnsEmptyDetailsArray(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	resp := doRawRequest(t, "POST", ts.url("/v1/users"), `{`, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}

	result := decodeBody(t, resp)
	details, ok := result["details"].([]interface{})
	if !ok {
		t.Fatalf("expected details array, got %T", result["details"])
	}
	if len(details) != 0 {
		t.Fatalf("expected empty details array, got %v", details)
	}
}

func TestRejectsTrailingJSON(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	body := `{"name":"Test User","email":"trailing@example.com","phoneNumber":"+447700900001","password":"password123","address":{"line1":"1 Test Street","town":"London","county":"Greater London","postcode":"SW1A 1AA"}} {}`
	resp := doRawRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for trailing JSON, got %d", resp.StatusCode)
	}
}

func TestRejectsOversizedRequestBody(t *testing.T) {
	ts := newTestServer(t)
	defer ts.close()

	largeName := strings.Repeat("a", 1<<20+1)
	body := `{"name":"` + largeName + `","email":"large@example.com","phoneNumber":"+447700900001","password":"password123","address":{"line1":"1 Test Street","town":"London","county":"Greater London","postcode":"SW1A 1AA"}}`
	resp := doRawRequest(t, "POST", ts.url("/v1/users"), body, "")
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", resp.StatusCode)
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
