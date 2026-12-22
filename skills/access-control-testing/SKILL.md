---
name: access-control-testing
description: Use when testing whether a user can reach another user's objects (IDOR/BOLA) or higher-role functions (privilege escalation). Two-account method, bypass variants, mass assignment, minimal-data proof.
---

# Broken access control (IDOR, BOLA, privilege escalation)

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- **Two accounts you control** (A and B, plus an admin if the task provides one). Prove that A reaches B's object. Never change or delete objects of real users; to prove write access, change B's object (your own) and set it back.
- Keep the sample small: one or two foreign objects are proof. No bulk id enumeration, no downloading other people's documents beyond what shows whose they are.
- Mask personal data in evidence (names and emails: first letter plus domain).

## Map objects and roles

- From the traffic, list every request carrying an object reference: path segments (`/orders/1043`), query and body fields (`user_id`, `account`, `invoice`, `file`), headers (`X-User-Id`, `X-Tenant`), JWT claims, GraphQL ids (often base64 of `Type:123`).
- Note what each role can do in the UI, then look for calls the UI never makes for the lower role: admin routes in JavaScript bundles (`katana -jc`, then grep for `/admin`, `role`, `isAdmin`).
- Put a canary into B's objects (display name `canary-B-7f3`) so a hit is unambiguous.

## Tests

1. **Horizontal:** replay A's request with B's object id and A's session. Compare with A's own object and with a non-existent id (200 with data vs 403 vs 404).
2. **Vertical:** replay a privileged request with a normal session, then with no session.
3. **Write:** `PUT` / `PATCH` / `DELETE` on B's object with A's session; re-read it as B to confirm, then revert.
4. **Variants** when the direct call is blocked: other HTTP methods; `/api/v1/` vs `/api/v2/`; a trailing slash or `.json`; the id in the body instead of the path; parameter pollution (`id=A&id=B`); wrapping (`{"id":[B]}`, `{"id":{"id":B}}`); upper-case paths; `X-Original-URL` / `X-Rewrite-URL` headers.
5. **Mass assignment:** add fields the UI doesn't send (`role`, `is_admin`, `owner_id`, `tenant_id`, `price`, `verified`) to create and update calls on your own object and check whether they stick.
6. **Unpredictable ids aren't a fix:** UUIDs leak in other responses, emails, URLs, exports. Check whether A can learn B's id.

## Read responses carefully

- 200 with an empty body, or with A's own data, is not a hit. The proof is B's canary in A's response.
- Some APIs answer 200 to writes and change nothing: re-read the object as B.

## Report

- Severity: reading other users' personal or business data — high; changing or deleting it, or admin functions — high to critical; non-sensitive data — medium or low.
- Include both accounts' roles, A's request with B's id, the response with B's canary, and the same request with A's own id as a baseline.
- Fix: authorization on every object access on the server, derived from the session rather than from a client-supplied id or role; deny by default; ownership checks in one shared layer; strict input schemas against mass assignment.
