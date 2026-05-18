# Eagle Bank API

A REST API for the fictional Eagle Bank, implementing an updated OpenAPI specification derived from the provided challenge spec.

## Requirements

- Go 1.25+ (required by `golang.org/x/crypto` dependency)
- Optional for the walkthrough: `curl` and `jq`

## Build & Run

```bash
go build -o eaglebank ./cmd/server
./eaglebank
```

Or run directly:

```bash
go run ./cmd/server
```

The server starts on `:8080` by default. Set the `PORT` environment variable to a numeric port between `1` and `65535` to change this.

If `JWT_SECRET` is unset, the server generates a random development secret for that process and logs a warning. Set `JWT_SECRET` to a stable high-entropy value when you want tokens to remain valid across restarts.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Server listen port. Must be a number between `1` and `65535`. |
| `JWT_SECRET` | Random per process if unset | HMAC secret for signing/verifying JWT tokens. If set, it must be at least 32 characters. |

## Run Tests

```bash
go test ./...
```

Integration tests live in `internal/handler/integration_test.go` and exercise the full HTTP stack. Service unit tests are in `internal/service/service_test.go`.

Useful pre-submission checks:

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
```

## Quick Walkthrough

```bash
BASE=http://localhost:8080

# 1. Create a user
curl -s -X POST $BASE/v1/users \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Jane Doe",
    "email": "jane@example.com",
    "phoneNumber": "+447700900001",
    "password": "password123",
    "address": {
      "line1": "1 High Street",
      "town": "London",
      "county": "Greater London",
      "postcode": "SW1A 1AA"
    }
  }'

# 2. Login to get a JWT
TOKEN=$(curl -s -X POST $BASE/v1/auth/token \
  -H "Content-Type: application/json" \
  -d '{"email":"jane@example.com","password":"password123"}' | jq -r .token)

# 3. Create a bank account
ACCOUNT_NUMBER=$(curl -s -X POST $BASE/v1/accounts \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"name":"Personal Account","accountType":"personal"}' | jq -r .accountNumber)

# 4. Deposit money (use the accountNumber from step 3)
curl -s -X POST $BASE/v1/accounts/$ACCOUNT_NUMBER/transactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":500.00,"currency":"GBP","type":"deposit","reference":"Salary"}'

# 5. Withdraw money
curl -s -X POST $BASE/v1/accounts/$ACCOUNT_NUMBER/transactions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":100.00,"currency":"GBP","type":"withdrawal","reference":"ATM"}'

# 6. Check balance
curl -s $BASE/v1/accounts/$ACCOUNT_NUMBER -H "Authorization: Bearer $TOKEN"

# 7. View transactions
curl -s $BASE/v1/accounts/$ACCOUNT_NUMBER/transactions -H "Authorization: Bearer $TOKEN"
```

## OpenAPI Specification

The updated `openapi.yaml` is in the project root. Intentional differences from the original challenge files are documented in `DECISIONS.md`. In summary, it adds or clarifies:

- `POST /v1/auth/token` - authenticate via email/password, returns a JWT
- `password` field on `CreateUserRequest`
- `LoginRequest` and `TokenResponse` schemas
- corrected transaction ID patterns
- positive transaction amounts while still allowing zero account balances
- strict request schemas that reject unknown JSON fields
- `application/json` request bodies, explicit `null` rejection, and a 1 MiB request body limit
- account deletion is rejected while the account balance is non-zero
