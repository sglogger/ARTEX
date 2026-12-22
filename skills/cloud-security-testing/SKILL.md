---
name: cloud-security-testing
description: Use when assets run in AWS, Azure or Google Cloud. Public buckets, leaked cloud keys, subdomain takeover via dangling CNAMEs, exposed config endpoints, metadata via SSRF — external and read-only.
---

# Cloud exposure (external)

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- External view only. Don't attack the cloud provider, and don't touch resources that aren't the target's. Bucket names are global: a name that matches is not proof of ownership — confirm it through references on the target's own pages or DNS.
- **Keys you find:** record where they were found and mask them (first 4 and last 4 characters). Don't use them unless the task explicitly allows it, and then only an identity call (AWS `sts get-caller-identity`) — no listing, reading or changing of resources. The aws, az and gcloud CLIs are not in the image.
- Buckets are read-only: list and read one harmless object at most. Never upload, delete or change permissions.

## Find cloud assets

- DNS: CNAMEs to `*.s3.amazonaws.com`, `*.cloudfront.net`, `*.blob.core.windows.net`, `*.azurewebsites.net`, `*.trafficmanager.net`, `*.storage.googleapis.com`, `*.appspot.com`, `*.herokuapp.com` (`dnsx -cname -resp`).
- Responses and JavaScript: bucket URLs and `x-amz-*`, `x-ms-*`, `x-goog-*` headers.
- Secrets: `trufflehog filesystem <dir>` on downloaded JavaScript bundles; `trufflehog git <url>` on the target's public repositories.

## Storage buckets

| Provider | Anonymous listing |
|---|---|
| AWS S3 | `curl -s "https://<bucket>.s3.amazonaws.com/?list-type=2"` — an XML listing means public listing |
| Azure Blob | `curl -s "https://<account>.blob.core.windows.net/<container>?restype=container&comp=list"` |
| Google Cloud Storage | `curl -s "https://storage.googleapis.com/<bucket>"` |

- Guess names sparingly: a handful of variations of the target's names (`<name>-backup`, `-dev`, `-assets`, `-prod`), not big wordlists.
- `AccessDenied` means the bucket exists and is private — fine. `NoSuchBucket` behind a CNAME of the target is a takeover lead.

## Subdomain takeover

A target hostname whose CNAME points to a cloud resource that no longer exists: `NoSuchBucket`, Azure "404 Web Site not found", Heroku "No such app", an unclaimed GitHub Pages site. `nuclei -tags takeover` checks the fingerprints. **Don't claim the resource** unless the task allows it; the dangling record plus the provider's "not found" fingerprint is the finding.

## Metadata and configuration endpoints

- Instance metadata is only reachable through SSRF: follow **ssrf-testing** (index only, never use returned credentials).
- Exposed configuration and serverless endpoints: function URLs without authentication, `/.env`, `/actuator/env`, `/config.json` with keys (`nuclei -tags exposure,config,cloud`). Container and Kubernetes APIs: **container-security-testing**.

## Report

- Severity: public bucket with personal or sensitive data, or writable — critical; working cloud keys exposed — critical (state whether they were tested); subdomain takeover possible — high; public bucket with only public assets — info or low.
- Include the URL, the response proving the state (listing excerpt, error fingerprint), and the masked key with its location.
- Fix: block public access at account level; least-privilege bucket policies; rotate and remove exposed keys; delete DNS records before the cloud resources they point to; IMDSv2.
