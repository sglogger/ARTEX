---
name: injection-other-testing
description: Use for template injection (SSTI, {{7*7}}), NoSQL operator injection ($ne, $regex), LDAP, XPath and CRLF/header injection. Detection probes, engine identification, harmless proofs.
---

# Other injections: SSTI, NoSQL, LDAP, XPath, CRLF

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- SSTI is often code execution. Prove that the template is evaluated and name the engine. Go to command level only if the task asks for proof of code execution, and then only `id` / `hostname` as in **command-injection-testing**.

## Server-side template injection

1. **Evaluation:** send `${{<%[%'"}}%\` and look for template errors, then arithmetic probes, reading the raw response: `{{7*7}}`, `${7*7}`, `#{7*7}`, `<%= 7*7 %>`, `{7*7}`, `*{7*7}`, `@(7*7)`. `49` in the output means evaluation.
2. **Engine:**
   - `{{7*'7'}}` gives `49` in Twig and `7777777` in Jinja2.
   - `${7*7}` points to FreeMarker, Velocity or Thymeleaf (Java); `#{7*7}` to Thymeleaf or JSF EL; `<%= 7*7 %>` to ERB or EJS; `@(7*7)` to Razor.
   - Error messages and stack traces usually name the engine.
3. **Client-side** template injection (AngularJS `{{constructor.constructor('alert(1)')()}}`) runs in the browser: that is XSS, see **xss-testing**.
4. `nuclei -tags ssti` has detection templates for common engines.

## NoSQL injection (MongoDB and similar)

- JSON body: replace a value with an operator: `{"username":"<own user>","password":{"$ne":null}}`, `{"$gt":""}`, `{"$regex":"^a"}`.
- Form or query string: `password[$ne]=x`, `username[$regex]=^adm`.
- `$where` with JavaScript (`"$where":"sleep(3000)"`) as a time-based proof, short delays only.
- Proof: a login or lookup that succeeds without the right value (your own account), or a boolean difference between a true and a false `$regex`. Don't walk other users' passwords out with regex; one character shows it.

## LDAP injection

- Inputs used in directory searches: intranet logins, people and phone-book searches, SSO.
- Probes: `*` (a wildcard returning more results), `*)(uid=*))(|(uid=*` to break out of the filter, `<own user>)(|(password=*)` in login forms. Library errors (`Bad search filter`) confirm.
- Proof: a wildcard or always-true filter that changes the result count, or a login without the right password for your own account.

## XPath injection

- Inputs used to query XML data (older apps, SOAP backends).
- Probes: `' or '1'='1`, `' or ''='`, and the boolean pair `' and '1'='1` / `' and '1'='2`.
- Proof: a boolean difference or a login bypass with your own account. Reading the XML document beyond a node name or two is not needed.

## CRLF / header injection

- Values reflected in response headers: `Location` after redirects, `Set-Cookie`, custom headers, download filenames.
- Probe: `%0d%0aX-Artex-Test:%20crlf` (also try `%0a` alone and `\r\n` inside JSON). Proof: the injected header appears as a separate header in the raw response (`curl -i`).
- Impact: setting cookies (session fixation), response splitting, XSS through an injected body. Log injection alone is low.

## Report

- Severity: SSTI with evaluation — high, critical with code execution; NoSQL or LDAP authentication bypass — high; boolean-only data exposure — medium; CRLF with cookie or XSS impact — medium, header only — low.
- Include the probe, the raw response showing the effect, and the identified engine or backend.
- Fix: never build templates or queries from input — pass data as variables; a sandboxed template engine; check types (reject objects where strings are expected); escape LDAP/XPath special characters or use parameterized APIs; reject CR and LF in header values.
