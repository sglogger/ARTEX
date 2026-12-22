---
name: sqli-testing
description: Use when testing a parameter, header, cookie or JSON field for SQL injection (SQL errors, numeric ids, sort/filter parameters). Boolean and time detection, sqlmap through the recording proxy, read-only proof.
---

# SQL injection

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`. sqlmap needs its `--proxy` flag.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- **Read-only proof.** Never use `--dump`, `--dump-all`, `--os-shell`, `--os-pwn`, `--file-write`, `--sql-shell` or stacked `INSERT/UPDATE/DELETE/DROP`. Never `--risk 3`: its OR-based payloads can change every row when the injected query is an UPDATE or DELETE. Data rows only when the task explicitly allows it, then `--start 1 --stop 5`.

## Where to look

- Parameters that select, filter or order data: `id`, `cat`, `sort`, `order`, `filter`, `search`, date ranges, paging, report and CSV exports.
- JSON and XML bodies, cookies (`lang`, tracking ids), headers the app stores or logs (`User-Agent`, `X-Forwarded-For`, `Referer`).
- Second order: a value stored now and used in a query later (profile name, address). Check the pages that display or process it.
- `ORDER BY` and column names usually can't be bound as parameters, so they are a frequent hole even in otherwise safe code.

## Detect

Compare every probe against the baseline response of the original value (status, length, a stable text marker):

| Context | True / false pair |
|---|---|
| Numeric `id=5` | `5 AND 1=1` / `5 AND 1=2`; also `6-1` should behave like `5` |
| String `q=abc` | `abc' AND '1'='1` / `abc' AND '1'='2` |
| ORDER BY | `sort=1` vs `sort=999`; `sort=(CASE WHEN 1=1 THEN name ELSE id END)` vs `1=2` |
| Errors | a single `'`, `"`, `\` or `)`; note the database-specific error text |

- Time-based only when boolean shows nothing: `' AND SLEEP(5)-- -` (MySQL), `'||pg_sleep(5)--` (PostgreSQL), `';WAITFOR DELAY '0:0:5'--` (MSSQL). Compare delays of 0, 5 and 10 seconds and repeat; network jitter fakes single hits.
- An SQL error alone is information disclosure, not yet injection. Confirm with a boolean pair.

## Confirm with sqlmap

Save the confirming request from the traffic as `req.txt` (keeps cookies, CSRF tokens and headers) and test one parameter:

```bash
sqlmap -r req.txt -p <param> --batch --level 1 --risk 1 --random-agent \
  --output-dir=sqlmap ${HTTP_PROXY:+--proxy "$HTTP_PROXY"}
```

- `--level 2` adds cookies, `--level 3` adds `User-Agent` and `Referer`. Raise the level only for the parameter you suspect.
- Once known, `--dbms=postgresql --technique=BT` makes it faster and quieter.
- WAF in the way (`wafw00f`, 403 only on payloads): try one tamper at a time (`--tamper=space2comment`, `between`, `charencode`), not a long chain.
- After confirmation: `--banner --current-user --current-db --is-dba`, and `--dbs` at most. That is the proof.

## NoSQL

JSON bodies against MongoDB-style backends behave differently: see the **injection-other-testing** skill.

## Report

- Severity: usually high. Critical when the account is DBA/superuser, stacked queries work, or credentials and personal data are reachable through it.
- Include the parameter, the boolean or time pair with both responses, the sqlmap banner and current user, and the DBMS.
- Fix: parameterized queries / prepared statements; an allow-list for identifiers in `ORDER BY` and column names; a least-privilege database account.
