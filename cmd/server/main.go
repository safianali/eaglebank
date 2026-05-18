package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/eaglebank/internal/handler"
	"github.com/eaglebank/internal/middleware"
	"github.com/eaglebank/internal/service"
	"github.com/eaglebank/internal/store"
)

func main() {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = generateDevelopmentSecret()
		log.Println("WARNING: JWT_SECRET is not set. Using a random development secret for this process only.")
	} else if len(jwtSecret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters")
	}

	userStore := store.NewUserStore()
	accountStore := store.NewAccountStore()
	transactionStore := store.NewTransactionStore()

	userService := service.NewUserService(userStore, accountStore)
	accountService := service.NewAccountService(userStore, accountStore, transactionStore)
	transactionService := service.NewTransactionService(transactionStore, accountStore)

	authHandler := handler.NewAuthHandler(userService, jwtSecret)
	userHandler := handler.NewUserHandler(userService)
	accountHandler := handler.NewAccountHandler(accountService)
	txnHandler := handler.NewTransactionHandler(transactionService)

	authMW := middleware.JWTMiddleware(jwtSecret, userService.Exists)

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

	addr := listenAddress()

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Eagle Bank API starting on %s", addr)
		errCh <- server.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server failed: %v", err)
		}
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Fatalf("Server shutdown failed: %v", err)
		}
	}
}

func listenAddress() string {
	port := os.Getenv("PORT")
	if port == "" {
		return ":8080"
	}

	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		log.Fatal("PORT must be a number between 1 and 65535")
	}
	return ":" + port
}

func generateDevelopmentSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("Generating development JWT secret: %v", err)
	}
	return base64.StdEncoding.EncodeToString(b)
}
