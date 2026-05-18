# Design Decisions & Tradeoffs

## Standard Library Router Over Third-Party Framework

**Chosen**: Go 1.22+ `http.ServeMux` with method-based routing and path parameters.

**Alternatives**: chi, gin, echo, fiber.

**Tradeoff**: The stdlib router has no built-in middleware chaining or route grouping, requiring manual wiring in `main.go`. In return, we get zero framework lock-in, full compatibility with `net/http` handlers and `httptest`, and no external dependency for what is ultimately a small number of routes. For a project of this size, the simplicity outweighs the minor boilerplate.

## No Validation Library

**Chosen**: Manual validation in handler code.

**Alternatives**: `go-playground/validator` with struct tags, or OpenAPI code generation with `oapi-codegen`.

**Tradeoff**: Manual validation is more code but is completely transparent - you can see exactly what's being validated and what error messages are returned. Struct-tag validation hides behaviour in annotations and produces error messages that don't always match the API spec. Code generation would be the best option for a larger API, but adds complexity and a generation step that wasn't justified for this small API.

**If this were production**: I would use `oapi-codegen` to generate types and a strict server interface from the OpenAPI spec, ensuring the implementation can't drift from the contract.

## In-Memory Storage

**Chosen**: Go maps with `sync.RWMutex`, defensive copies on reads/writes, and a small service-level mutex for related in-memory mutations.

**Alternatives**: SQLite, PostgreSQL, or an embedded key-value store.

**Tradeoff**: Data is lost on restart and there's no query flexibility. The store methods (`Create`, `Get`, `Update`, `Delete`, `List`) map directly to database operations, but a real database swap would still require concrete database stores or interfaces at the service boundary. The stores return copies rather than mutable stored pointers, and user deletion/account creation/account deletion/transaction creation are serialized to avoid orphaned in-memory records. For a take-home test, in-memory storage eliminates database setup, migrations, and test isolation - the reviewer can build and run immediately.

I deliberately did not add file-based persistence. A JSON file or ad hoc local log would make the challenge harder to run while still failing important banking concerns such as transactions, crash safety, locking across processes, backups, and auditability. If persistence is required, the right next step is a transactional database, not partial disk persistence.

## In-Memory Concurrency Model

**Chosen**: A coarse service-level mutex for cross-store mutations, plus per-store `sync.RWMutex` locks.

**Tradeoff**: The global service mutex is intentionally simple. It prevents process-local inconsistencies when a mutation touches multiple in-memory stores, such as creating a transaction while updating an account balance. It is acceptable for a take-home API and keeps the correctness story easy to inspect.

The downside is that money-moving writes are globally serialized. Reads can still proceed through store-level read locks, but a workload such as 1,000,000 transaction creates per minute would not be an appropriate target for this design. At that scale I would move consistency into PostgreSQL transactions with row-level locking on the affected account, add idempotency keys for transaction creation, paginate list endpoints, and horizontally scale stateless API instances.

The transaction service now generates the transaction ID before mutating the account balance, so a late ID-generation failure cannot change a balance without a corresponding transaction record.

## Two External Dependencies Only

**Chosen**: `golang-jwt/jwt/v5` and `golang.org/x/crypto` (bcrypt).

**Tradeoff**: JWT and bcrypt are non-negotiable - implementing either from scratch would be insecure and a red flag. But I otherwise minimised dependencies to reduce supply-chain risk and keep the project auditable. Notably absent:

- **No logging library**: `log` from stdlib is sufficient for startup messages. Structured request logging (e.g., `slog`) would be added in production.
- **No HTTP framework**: See above.
- **No ORM**: No database to map.

## JWT Over Session-Based Auth

**Chosen**: Stateless JWT with HMAC-SHA256.

**Alternatives**: Session cookies with server-side state, or RSA-signed JWTs.

**Tradeoff**: HMAC is simpler (single shared secret) and sufficient for a single-service API. RSA would be better for microservice architectures where only the auth service has the private key. Sessions would add server-side state and complexity for no benefit in a stateless API. The middleware requires HS256, an expiration, and a token subject that still maps to an existing user. JWTs still cannot be actively revoked without a blocklist, so in production I would add token revocation or short-lived access tokens with refresh tokens.

## Authentication Endpoint and Password Field

**Chosen**: Added `password` as a required field to `CreateUserRequest`, plus a new `POST /v1/auth/token` endpoint with `LoginRequest`/`TokenResponse` schemas.

**Tradeoff**: The original spec has no credential mechanism, which makes real authentication impossible. The PDF explicitly says to add the auth endpoint and submit the updated spec. Adding `password` to user creation is the minimal change that makes the flow work end-to-end.

The password is stored as a bcrypt hash and is never returned in API responses. Passwords are limited to 72 bytes because bcrypt only operates on passwords up to that length; rejecting longer inputs avoids a surprising internal hashing error.

## Other OpenAPI Corrections

**Chosen**: The submitted OpenAPI intentionally fixes or clarifies several parts of the original spec.

**Tradeoff**: The goal is to keep the implementation honest against the submitted contract while correcting likely source-spec mistakes:

- The original transaction ID pattern, `^tan-[A-Za-z0-9]$`, only allows one alphanumeric character after `tan-` but gives `tan-123abc` as an example. The submitted spec uses `^tan-[A-Za-z0-9]+$`, and the code generates `tan-<12 alphanumeric characters>`.
- Transaction creation requires positive amounts (`minimum: 0.01`) because a zero-value deposit or withdrawal is not meaningful. Account balances still allow `0.00`, because newly created accounts start at zero.
- The PDF prose uses `accountId`, while the OpenAPI uses `accountNumber` with the `^01\d{6}$` pattern. The implementation follows the OpenAPI route parameter and response field name.
- `POST /v1/users` now documents the same structured `BadRequestErrorResponse` used by the rest of the API.
- Several copied OpenAPI descriptions were corrected to refer to the actual resource being accessed.
- Request schemas set `additionalProperties: false` because the implementation deliberately rejects unknown JSON fields.
- Body endpoints require `Content-Type: application/json`, reject explicit `null` values, reject trailing JSON values, and document the 1 MiB request body limit.
- Amount schemas use `multipleOf: 0.01` to match the code's two-decimal-place validation.
- Non-empty string fields document a non-whitespace pattern because the code trims whitespace for required-name/address validation.
- The original spec incorrectly uses `format` instead of `pattern` for regex constraints on `accountNumber`, `userId`, and `phoneNumber` fields. The submitted spec corrects these to use the standard OpenAPI `pattern` keyword.
- Update request schemas (`UpdateUserRequest`, `UpdateBankAccountRequest`) include `minProperties: 1` to document that empty PATCH bodies are rejected.
- The `userId` field in `TransactionResponse` is always returned by the implementation for API usability, even though the original spec marks it as optional. This ensures clients can always identify the user who created a transaction.
- 413 (Request Entity Too Large) and 415 (Unsupported Media Type) responses are documented on all endpoints that accept request bodies. The original spec omits these, but the implementation enforces content-type and size limits for security.
- Account deletion returns 409 (Conflict) when the balance is non-zero. The original spec does not define this response, but allowing deletion of accounts with funds would be a data integrity issue.

## bcrypt Over SHA-256 for Password Hashing

**Chosen**: bcrypt.

**Tradeoff**: bcrypt is computationally expensive by design, which is the entire point for password hashing. SHA-256 (even with a salt) is too fast and vulnerable to GPU-based brute force. The `golang.org/x/crypto` dependency is from the Go team's extended stdlib and is universally trusted. The login path performs a dummy bcrypt comparison for unknown emails to reduce timing-based email enumeration, at the cost of extra CPU for invalid login attempts. A production system would pair that with rate limiting and monitoring.

## Email Case Normalization

**Chosen**: Emails are lowercased on storage and lookup.

**Tradeoff**: RFC 5321 specifies that the local part of an email (before the @) is technically case-sensitive, but virtually all email providers treat addresses case-insensitively. Normalizing to lowercase prevents duplicate accounts for the same effective address (e.g., `User@Example.com` and `user@example.com`) and ensures consistent login behavior. The email uniqueness constraint and login lookup both use the normalized form.

## Authorization in the Service Layer

**Chosen**: Authentication is handled in middleware. Resource ownership checks live in the service layer, not the handler.

**Tradeoff**: The handler must pass the requesting user ID to every service method. This is more verbose than checking ownership in middleware, but it means resource ownership is enforced regardless of how the service is called. Middleware validates the JWT and ensures the subject still exists before protected endpoints run.

## Check Order: Existence Before Ownership

**Chosen**: When a user requests a resource, we check whether it exists before checking whether they own it. Non-existent resources return 404, not 403.

**Tradeoff**: This follows the challenge scenarios, which distinguish another user's existing resource (`403`) from a non-existent resource (`404`). That distinction does reveal resource existence to authenticated users. In a production API where enumeration resistance is more important than this explicit distinction, I would consider returning `404` for both non-existent and non-owned resources.

## Sequential Account Numbers

**Chosen**: Auto-incrementing counter producing `01000001`, `01000002`, etc.

**Tradeoff**: Sequential account numbers are simple and satisfy the required `^01\d{6}$` format. Predictability is acceptable here because account access is controlled by JWT ownership checks. The generator stops before producing values outside the documented pattern. The delete-user conflict check currently scans accounts by owner; a database implementation would index `ownerUserID`.

## Account Deletion and Transactions

**Chosen**: Deleting an account is only allowed when the balance is zero. Deleting an account also removes its in-memory transaction records.

**Tradeoff**: The challenge says transactions can be retrieved but not modified or deleted. This implementation provides no public endpoint to modify or delete individual transactions. When an account is deleted, its in-memory transaction records are removed to avoid unreachable orphan data because transaction retrieval is scoped under `/v1/accounts/{accountNumber}/transactions`. To avoid deleting visible funds, the API now rejects account deletion while the balance is non-zero. In a production banking system this lifecycle would need durable ledger/audit storage and stronger domain rules: accounts would usually be closed rather than hard-deleted, and transaction history would remain immutable.

## Test Strategy

**Chosen**: Integration tests exercising the full HTTP stack as the primary test layer, with a small set of service unit tests as a fast diagnostic layer.

**Alternatives**: Handler unit tests with mocked services; contract tests against the OpenAPI spec.

**Tradeoff**: Integration tests are slower (bcrypt hashing, HTTP round-trips) but catch routing, middleware, validation, authorization, business logic, and response formatting. Service tests cover focused business rules plus a few implementation risks that are hard to prove through HTTP alone, such as defensive store copies, exact amount parsing, and concurrent deposits. Handler unit tests with mocks would mostly prove that handlers call the right service method, not that the whole pipeline works.

## What I'd Change for Production

- **Database**: Replace in-memory stores with PostgreSQL, using database transactions and row-level locking for balance changes.
- **Structured logging**: `log/slog` for request-level correlation IDs, latency tracking, and error context.
- **Rate limiting**: On the auth endpoint to prevent brute-force attacks.
- **Idempotency keys**: On transaction creation to protect deposits/withdrawals from duplicate client retries.
- **Pagination and quotas**: For account and transaction list endpoints to avoid unbounded response and memory growth.
- **Token refresh**: Short-lived access tokens (15 min) with refresh tokens.
- **OpenAPI code generation**: `oapi-codegen` to generate types and a strict server interface, preventing spec drift.
- **Dockerfile**: Multi-stage build for a minimal container image.
- **CI pipeline**: lint, vet, test, and OpenAPI spec validation on every push.
