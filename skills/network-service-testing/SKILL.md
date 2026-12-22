---
name: network-service-testing
description: Use for non-HTTP services found by a port scan (SSH, FTP, SMTP, DNS, SMB, SNMP, LDAP, RDP, databases, Redis). Versions and CVEs, unauthenticated access, weak settings, read-only proof.
---

# Network services

## Ground rules

- Scope, rate limits and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- **Read-only.** Unauthenticated access is proven by *listing* something (databases, key names, shares), never by writing, deleting, flushing or reconfiguring (`FLUSHALL`, `CONFIG SET`, `DROP`, uploads to shares).
- Password guessing only when the task allows it: short default-credential lists, `-t 4`, stop at the first hit, watch for lockouts (pentest-tools → hydra). Never against Active Directory accounts without explicit permission (see **active-directory-testing**).
- Ports already known: scan only that port, don't rerun naabu or masscan.
- The traffic recording covers HTTP only. For other protocols, quote the trimmed command output in `report_finding`.
- `ALL_PROXY` points at the recording proxy, so `curl` with non-HTTP schemes (`ftp://`, `ldap://`) needs `--noproxy '*'`. nmap, ncat and the impacket scripts connect directly.

## Identify

```bash
nmap -sV -sC -p <port> <host> -oA nmap-<port>
```

Take product and version from the banner and look them up with `vuln_lookup` (product) or `cve_lookup` before trying anything else; KEV status and EPSS help decide what matters.

## Per service

| Service | Checks (read-only) |
|---|---|
| FTP 21 | anonymous login: `curl --noproxy '*' -s ftp://$H/ --user anonymous:anonymous`; cleartext auth; writable directories only noted, not written |
| SSH 22 | version and CVEs; auth methods (`nmap --script ssh-auth-methods -p 22 $H`); weak algorithms (`--script ssh2-enum-algos`) |
| SMTP 25/587 | open relay: `swaks --quit-after RCPT --to x@external.example --from y@external.example --server $H` (RCPT accepted is the proof, nothing is delivered); `VRFY`/`EXPN` user enumeration; STARTTLS offered |
| DNS 53 | zone transfer `dig axfr @$H <domain>`; open recursion for foreign names |
| SMB 139/445 | null session and shares (`smbclient -L //$H -N`, `enum4linux-ng -A $H`); signing not required (`nmap --script smb2-security-mode -p 445 $H`); SMBv1 |
| SNMP 161/udp | community strings (`onesixtyone`, `snmpwalk -v2c -c public $H 1.3.6.1.2.1.1`): system info, interfaces, sometimes users or configs |
| LDAP 389/636 | anonymous bind: `ldapsearch -x -H ldap://$H -s base namingcontexts` |
| RDP 3389 | NLA required? (`nmap --script rdp-enum-encryption -p 3389 $H`); version and CVEs |
| VNC 5900 | no authentication (`nmap --script vnc-info -p 5900 $H`) |
| IPMI 623/udp | `nmap -sU --script ipmi-version -p 623 $H`; hash retrieval only with explicit permission |
| MySQL 3306, PostgreSQL 5432, MSSQL 1433 | version; remote root/sa allowed; empty passwords. With access, only `SELECT version()` and the list of databases |
| MongoDB 27017 | `nmap --script mongodb-info,mongodb-databases -p 27017 $H` |
| Redis 6379 | `printf 'INFO server\r\n' \| ncat $H 6379`; data only by count and key names (`DBSIZE`, `SCAN 0 COUNT 10`); never `CONFIG SET`, `SAVE`, `FLUSH*`, `MODULE LOAD` |
| Elasticsearch 9200 | `curl -s http://$H:9200/_cat/indices?v` — index names and counts, not documents |
| Memcached 11211 | `printf 'stats\r\n' \| ncat $H 11211` |
| Docker 2375, kubelet 10250, etcd 2379 | see **container-security-testing** |

TLS on any port: `testssl.sh` or `sslscan` directly, never through the proxy (pentest-tools → TLS).

## Report

- Severity: unauthenticated access to data stores or management interfaces — high to critical; anonymous FTP/SMB with sensitive files — high; open mail relay — medium to high; SNMP `public` with configuration data — medium; outdated versions — by the matching CVE, weighted with KEV and EPSS; weak ciphers or SMB signing not required — low to medium.
- Include the command, its trimmed output, the version and the CVE references.
- Fix: bind internal services to localhost or private networks, firewall them, require authentication, disable anonymous access, update.
