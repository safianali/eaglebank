package model

import "time"

type Transaction struct {
	ID               string    `json:"id"`
	Amount           Amount    `json:"amount"`
	Currency         string    `json:"currency"`
	Type             string    `json:"type"`
	Reference        string    `json:"reference,omitempty"`
	UserID           string    `json:"userId"`
	AccountNumber    string    `json:"-"`
	CreatedTimestamp time.Time `json:"createdTimestamp"`
}

type CreateTransactionRequest struct {
	Amount    Amount `json:"amount"`
	Currency  string `json:"currency"`
	Type      string `json:"type"`
	Reference string `json:"reference,omitempty"`
}

type ListTransactionsResponse struct {
	Transactions []*Transaction `json:"transactions"`
}
