# Architecture

## Layered Design

```
Request → Router → Middleware (JWT) → Handler → Service → Store
```

Each layer has a single responsibility:

| Layer | Package | Role |
|---|---|---|
| Router | `cmd/server/main.go` | Maps HTTP methods+paths to handlers using Go 1.22+ `ServeMux` with method routing |
| Middleware | `internal/middleware` | Validates JWT signature/expiry/subject, checks the user still exists, injects `userID` into request context |
| Handler | `internal/handler` | Parses requests, validates input, calls service, writes responses |
| Service | `internal/service` | Business logic and authorization checks |
| Store | `internal/store` | In-memory data storage with `sync.RWMutex` and defensive copies |
| Model | `internal/model` | Domain types shared across all layers |

Dependencies flow inward: handler depends on service, service depends on store. No layer reaches outward.

## Data Flow Example: Deposit

1. Client sends `POST /v1/accounts/01000001/transactions` with `Authorization: Bearer <jwt>`
2. JWT middleware validates token, checks the `sub` claim still maps to an existing user, stores it in context
3. Handler reads `accountNumber` from path, deserialises JSON body, calls `TransactionService.Create(userID, accountNumber, req)`
4. Service checks: does the account exist? Does `account.OwnerUserID == userID`? Is the currency GBP? Is the amount valid? Would the balance exceed £10,000?
5. Service updates `account.Balance += amount` and creates a `Transaction` record
6. Handler serialises the transaction as JSON with status 201

## Authorization Model

Every authenticated endpoint enforces ownership: the JWT `sub` claim must match the resource owner.

- **Users**: `requestingUserID` must equal the path `userId`
- **Accounts**: `requestingUserID` must equal `account.OwnerUserID`
- **Transactions**: Authorization is through the account - the requesting user must own the account the transaction belongs to

Authentication is handled in middleware. Resource ownership checks are handled in the service layer, not the handler. This means ownership is enforced regardless of how the service is called (HTTP, future gRPC, CLI, etc.).

Check order follows the challenge scenarios: non-existent resources return `404`, while existing resources owned by another user return `403`. This intentionally distinguishes those cases for spec compliance. In a production API where resource enumeration is a concern, returning `404` for both non-existent and non-owned resources may be preferable.

## Storage

All data lives in-memory using Go maps protected by `sync.RWMutex`:

| Store | Key | Value |
|---|---|---|
| `UserStore` | `userID` | `*User` |
| `AccountStore` | `accountNumber` | `*Account` |
| `TransactionStore` | `accountNumber` → `transactionID` | `*Transaction` |

Stores copy data on insert/read/list so callers cannot mutate stored state without going through service methods. Related user/account/transaction mutations are serialized in the service layer to avoid orphaned records in the in-memory implementation.

Transactions are indexed by account for efficient listing. A `HasAccountsForUser` method on AccountStore enables the delete-user conflict check without exposing account data.

All data is lost on restart. The store method shapes map cleanly to database operations, but a database implementation would still require introducing concrete database stores or interfaces at the service boundary.

## Authentication

- `POST /v1/users` and `POST /v1/auth/token` are unauthenticated
- `POST /v1/auth/token` accepts email + password, returns a JWT signed with HMAC-SHA256
- Passwords are stored as bcrypt hashes
- JWTs expire after 24 hours, use the `sub` claim for the user ID, and must be signed with HS256
- All other endpoints require a valid `Authorization: Bearer <token>` header
- Invalid, expired, missing, wrong-algorithm, or stale-user tokens return 401

## ID Generation

| Entity | Format | Method |
|---|---|---|
| User | `usr-<12 chars>` | `crypto/rand` encoded to alphanumeric |
| Account | `01<6 digits>` | Auto-incrementing counter (`01000001`, `01000002`, ...) |
| Transaction | `tan-<12 chars>` | `crypto/rand` encoded to alphanumeric |

Account numbers use sequential generation to match the `^01\d{6}$` pattern from the spec and stop before exceeding that pattern. User and transaction IDs use random generation with collision retries.

## Error Responses

Two formats, matching the OpenAPI spec:

```json
// 401, 403, 404, 409, 413, 415, 422, 500
{ "message": "..." }

// 400 (validation errors)
{ "message": "...", "details": [{ "field": "...", "message": "...", "type": "..." }] }
```

## Request Validation

Validation is split between decoding, handlers, and services. JSON decoding rejects non-`application/json` request bodies, unknown fields, trailing JSON values, explicit `null` values, oversized bodies, and invalid amount precision. Handlers validate required fields, path patterns, basic formats, password length, and empty PATCH bodies. Services enforce business rules and enum-like constraints such as supported account type, transaction type, currency, amount limits, balance caps, insufficient funds, ownership, non-zero account deletion, and user/account lifecycle consistency.
