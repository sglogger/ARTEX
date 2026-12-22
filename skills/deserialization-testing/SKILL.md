---
name: deserialization-testing
description: Use when serialized objects pass through the client (Java rO0AB, .NET ViewState, PHP O:4:, Python pickle, @type JSON). Recognising formats, tamper tests, DNS-callback proof without code execution.
---

# Insecure deserialization

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- **Detection over execution.** A DNS or HTTP callback from the server proves that attacker data is deserialized. Gadgets that run commands only if the task asks for proof of code execution, and then only `id` / `hostname` as in **command-injection-testing**. No gadgets that write, delete or spawn processes, no long sleeps on production.

## Recognise

| Format | Markers |
|---|---|
| Java | `rO0AB` (base64), `aced0005` (hex), `application/x-java-serialized-object`, JSF `javax.faces.ViewState` |
| .NET | `__VIEWSTATE` (is the MAC enforced?), `AAEAAAD/////` (BinaryFormatter), `$type` in JSON (Json.NET `TypeNameHandling`) |
| PHP | `O:<len>:"Class"`, `a:<n>:{`, often base64- or URL-encoded in cookies |
| Python | pickle: base64 `gASV` / `gAN`, raw `\x80\x04` / `\x80\x03` |
| Ruby | Marshal: base64 `BAh` |
| JSON with types | `@type` (fastjson), `@class`, `$type`, `py/object` (jsonpickle) |
| YAML | `!!python/object`, `!ruby/object` accepted from input |

Decode what you find and note the class names: they reveal the framework and often its version (check it with `vuln_lookup`).

## Detect safely

- **Tamper:** change one byte or one field value. A stack trace naming a deserializer (`ObjectInputStream`, `unserialize()`, `BinaryFormatter`, `pickle`) shows server-side deserialization.
- **PHP:** change a property (`s:4:"user"` → `s:5:"admin"`, `b:0;` → `b:1;`) and watch the behaviour. This is often an authorization bug without any gadget.
- **Python pickle:** a pickle whose `__reduce__` returns `(socket.gethostbyname, ("<oast-host>",))` only resolves a name — a callback in `interactsh-client` (pentest-tools → Out-of-band) is the proof.
- **JSON with types:** a type that only resolves a name, e.g. fastjson `{"@type":"java.net.Inet4Address","val":"<oast-host>"}`, then watch for the DNS callback.
- **Java:** the URLDNS gadget only triggers a DNS lookup and needs no libraries on the target, but generating it needs ysoserial, **which is not in the ARTEX image**. Without it, report the exposed sink (format, location, tamper error) as a medium finding with evidence, not as code execution.
- **.NET ViewState:** a modified `__VIEWSTATE` accepted without a MAC error is the finding (MAC validation off). Exploitation needs the machine keys and ysoserial.net — out of scope here.

## Report

- Severity: a callback or behaviour change from your serialized data — high; code execution — critical; format exposed with a tamper error only — medium.
- Include the location, the decoded structure with class names, and the tamper or callback evidence.
- Fix: don't deserialize untrusted data; data-only formats (JSON without type information); sign serialized state with an HMAC and verify it; class allow-lists; update libraries with known gadget chains.
