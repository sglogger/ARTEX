---
name: csrf-testing
description: Use when cookie sessions protect state-changing actions (email/password change, settings, transfers). Token, SameSite, Origin/Referer and content-type checks; proof page against your own account only.
---

# Cross-site request forgery

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- Test only against your own account. Never send a proof page to real users or staff.
- Prove it with an action you can undo (display name, a preference).

## Is CSRF possible at all?

The browser must send the session by itself:

- The session is a **cookie**. Tokens that JavaScript puts into an `Authorization` header can't be forged cross-site.
- Cookie `SameSite`: `Strict` blocks cross-site requests; `Lax` (also the browser default when the attribute is missing) still allows top-level `GET` navigations; `None` allows all and requires `Secure`.

## Checks on a state-changing request

Replay the recorded request with curl, keeping the session cookie, and vary one thing at a time:

1. Remove the CSRF token (parameter and header). Still accepted?
2. Send an empty token, a token from your second account's session, a random token of the right length.
3. Switch `POST` to `GET` with the same parameters — this also matters for `Lax` cookies.
4. Switch `Content-Type` to a simple type (`application/x-www-form-urlencoded`, `text/plain`, `multipart/form-data`). A JSON API that accepts these can be called from a plain HTML form.
5. Remove or change `Origin` and `Referer` (`Origin: https://evil.example`, no `Referer`). Weak checks only look for the domain somewhere in the Referer: try `https://evil.example/?<target host>`.
6. Check that the token is bound to the session and not a fixed value.

## Proof page

Write a minimal HTML file into the working directory: an auto-submitting form for `POST`, an `<img>` or link for `GET`, performing the undo-able action. If browser automation is available (the **playwright-cli** skill), open it in your test account's session. Otherwise the curl replays above — foreign `Origin`, no token, accepted — are the evidence. Attach the HTML to the finding.

## Not CSRF, or low impact

- Login and logout CSRF: usually low.
- Actions that need a secret the attacker can't know (the current password): not exploitable.
- JSON-only endpoints that reject simple content types, without a permissive CORS policy.

## Report

- Severity: account takeover (email or password change) or moving money — high; other sensitive settings — medium; trivial actions — low.
- Include the action, why it works (token not checked, `SameSite=None`, method switch), the replayed request and response, and the proof HTML.
- Fix: synchronizer or double-submit tokens bound to the session; `SameSite=Lax` or `Strict` session cookies; verify `Origin`; re-authentication for critical changes.
