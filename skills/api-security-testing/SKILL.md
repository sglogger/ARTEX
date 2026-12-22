---
name: api-security-testing
description: Use when the target exposes a REST, GraphQL or JSON-RPC API. Specs and old versions, JWT/API key/OAuth checks, excessive data exposure, mass assignment, rate limits, GraphQL introspection and batching.
---

# API security

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- Collect endpoints first (the **api-recon** skill), then test. Authorization tests follow **access-control-testing**: two own accounts, minimal real data.
- Rate-limit tests are a short burst that shows whether a limit exists, not load.

## Find the surface

- Specifications: `/openapi.json`, `/swagger.json`, `/v2/api-docs`, `/v3/api-docs`, `/swagger-ui/`, `/api-docs`, `/graphql`, `/graphiql`, `/api/graphql`. A small ffuf run with an API wordlist (`ls /usr/share/seclists/Discovery/Web-Content/ | grep -i api`).
- Older and parallel versions: `/api/v1/` next to `/api/v2/`, `/internal/`, `/mobile/`, `/beta/`. Old versions often miss newer checks.
- Hidden parameters: `arjun` on interesting endpoints; fields in responses that requests may also accept.

## Authentication

- **JWT** (jwt_tool, see pentest-tools → Auth): `alg: none`; algorithm confusion (RS256 → HS256 signed with the public key); weak HS256 secret (offline crack); `kid` path or SQL injection; `jku` / `x5u` pointing elsewhere; `exp` not checked; the token still valid after logout or password change. Always pass `-cv` with a canary text.
- **API keys:** in JavaScript bundles and app configs (`trufflehog`); accepted in query strings (they end up in logs); not bound to a user or scope.
- **OAuth / OpenID Connect:** `redirect_uri` checks (other path, subdomain, an open redirect chained behind it); missing `state`; tokens in URLs (implicit flow); PKCE not enforced for public clients.
- Replay every recorded authenticated request once without `Authorization` and cookies: endpoints that still answer are unauthenticated.

## Authorization and data

- Object and function level: **access-control-testing**.
- **Excessive data exposure:** responses with fields the UI never shows (password hashes, tokens, internal flags, other users' emails). Compare the API response with what the page displays.
- **Mass assignment:** extra fields on create and update (`role`, `isAdmin`, `verified`, `owner_id`, `balance`).
- Query parameters: `limit=100000`, `fields=*`, `include=user.password`, filter operators that reach other tenants.

## GraphQL

- Introspection: `{"query":"{__schema{types{name fields{name}}}}"}`. If it's disabled, field suggestions in errors ("Did you mean …") still leak names.
- Every query and mutation needs its own authorization check — also through nested fields (`order { user { email } }`).
- Batching: a JSON array of operations or aliases (`a1: login(...) a2: login(...)`) bypasses per-request rate limits. Show it with 2 or 3 aliases, not a brute force.
- Depth and complexity limits: one moderately nested query shows a missing limit. Don't send queries built to exhaust the server.

## Rate limits

Send 20 to 30 quick requests to login, one-time-code verification, password reset and expensive endpoints, and look for 429 or lockout. A missing limit on one-time codes or 2FA is high severity; elsewhere usually low or medium.

## Report

- Include the endpoint, method, the exact request and response, and which check is missing.
- Fix: authorization per object and function in one central layer; response schemas that filter fields; strict input schemas that reject unknown fields; rate limits per user and IP; introspection off in production; retire old API versions.
