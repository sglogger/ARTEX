---
name: active-directory-testing
description: Use for internal Windows / Active Directory targets (domain controllers, SMB, Kerberos). Anonymous and credentialed enumeration, secrets in shares, Kerberoasting, AS-REP roasting, delegation, SMB signing.
---

# Active Directory

## Ground rules

- Scope, rate limits and safe defaults come from the **pentest-tools** skill. Load it before the first tool run. Check each impacket script with `command -v` before relying on it.
- Active Directory testing touches real accounts. **No password spraying or guessing against domain accounts** unless the task explicitly allows it and names the lockout policy; then at most one password per account per lockout window.
- **No credential dumping** (`secretsdump.py`, DCSync, LSASS) unless the task explicitly allows it. Kerberoast and AS-REP hashes may be requested; crack them offline only if allowed. Never store passwords or full hashes in facts — mask them (the first 6 characters identify a hash).
- No changes to directory objects: no new users, no ACL or GPO edits, no relaying.
- These protocols are not recorded by the traffic proxy. Quote the trimmed command output in `report_finding`.

## Without credentials

```bash
nmap -sV -p 53,88,135,139,389,445,464,636,3268,3269,5985 <dc> -oA nmap-dc
enum4linux-ng -A -oJ e4l <dc>          # null session: domain, password policy, users if allowed
smbclient -L //<dc> -N                  # shares via null session
ldapsearch -x -H ldap://<dc> -s base namingcontexts
# only if anonymous bind returns data:
ldapsearch -x -H ldap://<dc> -b "DC=corp,DC=local" "(objectClass=user)" sAMAccountName
```

- **AS-REP roasting** with a user list from a null session or OSINT: `GetNPUsers.py corp.local/ -usersfile users.txt -no-pass -dc-ip <dc> -format hashcat`. Every hash returned is an account without Kerberos pre-authentication.
- **SMB signing:** `nmap --script smb2-security-mode -p 445 <hosts>` — "not required" on servers allows relay attacks. Report it; don't relay.
- LLMNR/NBT-NS poisoning needs a listener on the internal network (responder is not in the image) — out of scope here.

## With credentials from the task

```bash
enum4linux-ng -A -u <user> -p '<pass>' <dc>
GetADUsers.py -all corp.local/<user>:'<pass>' -dc-ip <dc>                                    # users, last logon, password age
GetUserSPNs.py corp.local/<user>:'<pass>' -dc-ip <dc> -request -outputfile kerberoast.txt    # Kerberoasting
findDelegation.py corp.local/<user>:'<pass>' -dc-ip <dc>                                     # (un)constrained delegation
smbclient //<server>/<share> -U 'corp.local/<user>%<pass>' -c 'recurse ON; ls'               # read access only
```

- Readable shares: scripts and configs with passwords — `SYSVOL` Group Policy Preferences (`cpassword` in `Groups.xml`), `*.ps1`, `*.bat`, `*.vbs`, `web.config`, `unattend.xml`. Download only the file that proves it and mask the secret.
- Password policy (minimum length, lockout threshold), accounts with `PasswordNeverExpires` or `DONT_REQ_PREAUTH`, members of privileged groups (Domain Admins, Enterprise Admins, Account Operators, Backup Operators).
- Certificate services: find the CA (`ldapsearch` for `pKIEnrollmentService` under the configuration naming context). Template misconfigurations need certipy, which is not in the image — note the CA as a lead.

## Report

- Severity: credentials in shares or GPP — high to critical; a Kerberoastable privileged account with a crackable password — critical; AS-REP-roastable accounts, unconstrained delegation, SMB signing not required — medium to high; anonymous enumeration of users and policy — medium; weak password policy — medium.
- Include the trimmed command output, masked secrets and the affected accounts or hosts.
- Fix per finding: remove secrets from shares and GPP; long random passwords or gMSA for service accounts; require Kerberos pre-authentication; require SMB signing; restrict anonymous LDAP and SMB; disable NTLMv1, LLMNR and NBT-NS.
