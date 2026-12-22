---
name: ssrf-testing
description: Use when the server fetches a URL or host you supply (previews, webhooks, import from URL, PDF renderers). Blind detection via interactsh, minimal proof of internal reach, cloud metadata without using credentials.
---

# Server-side request forgery

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- The target's internal network is not in scope by default. Prove that the server can reach it with one or two requests; don't map or scan it through the bug.
- **Cloud metadata:** the metadata index or the instance id is the proof. Never use credentials that come back (IAM keys, tokens): no cloud API calls with them, don't store them in facts, mask them in evidence (first 4 characters).
- No `gopher://` or `dict://` payloads that send commands to internal services (Redis, memcached, SMTP). Showing that the scheme is accepted is enough.

## Find candidates

Parameters such as `url`, `uri`, `link`, `src`, `dest`, `redirect`, `callback`, `webhook`, `feed`, `image`, `avatar_url`, `import`, `host`, `domain`; HTML-to-PDF and screenshot exports; "upload from URL"; OAuth `request_uri` / `logo_uri`; XML with external entities (see **xxe-testing**); SVG uploads.

## Detect

1. Start `interactsh-client` (pentest-tools → Out-of-band) and submit `https://<oast-host>/ssrf-<param>`.
2. A DNS hit alone means the name was resolved, often by a validator. An HTTP hit from the target's egress IP with a server-side `User-Agent` (Java, python-requests, Go-http-client, curl, headless Chrome) means the server fetched it. Record both.
3. Non-blind: compare responses for an external URL, a reachable internal one and a closed port — status, size or timing for `http://127.0.0.1:<open port>/` against `http://127.0.0.1:1/`.

## Prove internal reach (one or two of these)

- A loopback service of the server itself: `http://127.0.0.1/`, `http://localhost:<port>/` for a port you know is open on that host.
- Cloud metadata, index only:
  - AWS: `http://169.254.169.254/latest/meta-data/` (if this works without a token, IMDSv1 is enabled — note it)
  - Google Cloud: `http://metadata.google.internal/computeMetadata/v1/` (needs the header `Metadata-Flavor: Google`)
  - Azure: `http://169.254.169.254/metadata/instance?api-version=2021-02-01` (needs the header `Metadata: true`)
- `file:///etc/hostname` if `file://` is accepted — prefer it to `/etc/passwd`.

## Filter bypasses (one at a time)

- Other IP notations: `http://2130706433/`, `http://0x7f000001/`, `http://127.1/`, `http://[::ffff:127.0.0.1]/`, `http://0/`.
- A DNS name resolving to an internal address (`127.0.0.1.nip.io`).
- Redirects: an allowed URL that answers with a redirect to the internal one. The public interactsh hosts can't send redirects; use a redirector only if the task provides one.
- Parser confusion: `http://allowed.example@127.0.0.1/`, `http://127.0.0.1#@allowed.example/`, upper-case schemes.
- DNS rebinding only when the task provides a controlled rebinding domain.

## Report

- Severity: blind SSRF with external callbacks only — medium (low if DNS only); internal service content or `file://` read — high; cloud metadata reachable — high, critical if credentials are exposed (say that they were not used).
- Include the parameter, the payload, the callback entry or the response with internal content, and the egress IP / `User-Agent`.
- Fix: allow-list hosts and schemes; resolve and check the IP after DNS and after every redirect; block loopback, link-local and private ranges; IMDSv2 and the metadata headers; no redirects in server-side fetchers.
