---
name: container-security-testing
description: Use when Docker, Kubernetes, kubelet, etcd, registries or container dashboards are exposed, or the app runs in a container. Unauthenticated access and secrets, strictly read-only.
---

# Containers and orchestration (exposure)

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- **Read-only.** Never create, exec into, start, stop or delete containers or pods. Don't push to registries; read the catalogue and one manifest at most. A listing proves the exposure.
- Secrets in environment variables, config maps or image layers: show that they are readable, and mask them.

## Checks

| Endpoint | Probe (read-only) | Exposed means |
|---|---|---|
| Docker API 2375 (HTTP) / 2376 (TLS) | `curl -s http://$H:2375/version`, `/containers/json`, `/images/json` | full host takeover is possible (a container with the host filesystem mounted) — critical; don't demonstrate it |
| Kubernetes API 6443 / 8443 | `curl -sk https://$H:6443/version`, `/api/v1/namespaces`, `/api/v1/pods` without a token | anonymous access to cluster objects |
| Kubelet 10250 / read-only 10255 | `curl -sk https://$H:10250/pods`, `curl -s http://$H:10255/pods` | pod specs including environment variables; on 10250 without auth, exec is possible — don't use it |
| etcd 2379 | `curl -s http://$H:2379/version`, `/v2/keys` (v2 API); the v3 API needs etcdctl, which is not in the image | cluster secrets readable |
| Registry 5000 or `/v2/` | `curl -s https://$H/v2/_catalog`, `/v2/<repo>/tags/list`, one manifest | image names, sometimes secrets in layers |
| Dashboards | Kubernetes Dashboard, Portainer (`/api/status`), Rancher, Traefik (`/api/rawdata`), Consul (`/v1/agent/self`) | admin interface without login |

`nuclei -tags docker,kubernetes,k8s,devops,exposure` covers many of these. Self-signed certificates: `-k` with curl.

## Application running in a container

Signs: `/.dockerenv` or container ids in `/proc/1/cgroup` through a file-read bug, host names like `a1b2c3d4e5f6`, the Kubernetes service account token at `/var/run/secrets/kubernetes.io/serviceaccount/token` readable through LFI or SSRF. Reading the token proves the impact. Don't use it against the API server unless the task allows it, and then only one read-only request (`GET /api/v1/namespaces/<ns>/pods`).

## Report

- Severity: unauthenticated Docker API, kubelet exec, Kubernetes API with write access — critical; read-only cluster or pod listing with secrets — high; open registry catalogue — medium, high if images contain secrets; version disclosure — info.
- Include the request and the trimmed response proving access.
- Fix: never expose the Docker API over TCP without mutual TLS; disable anonymous authentication on the API server and kubelet; network policies and firewalls for management ports; authentication on registries and dashboards; secrets in a secret manager instead of environment variables.
