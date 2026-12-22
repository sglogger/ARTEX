<div align="center">

# ARTEX

Autonomous AI penetration testing system (Go backend + Next.js frontend)

**This is a fork.** ARTEX was created by [Autumn-27](https://github.com/Autumn-27). This repository is a fork of [sharenjun/ARTEX-main](https://github.com/sharenjun/ARTEX-main), which continued the original project. I am not the original author.

Issues for this fork are welcome. Some updates may turn out to be regressions; please report them.

</div>

---

## Fork history and what changed

| Stage | Repository | Contribution |
| --- | --- | --- |
| Original | [Autumn-27](https://github.com/Autumn-27) (the original ARTEX repository is no longer public) | ARTEX up to v0.3.15 and the [norma](https://github.com/Autumn-27/norma) agent SDK, vendored under [`norma/`](norma/) |
| Upstream of this fork | [sharenjun/ARTEX-main](https://github.com/sharenjun/ARTEX-main) | Continued from v0.3.15 to v0.4.3: ScopeSentry background sync, finding-case reports, finding retest, completion checks and recovery fixes ([v0.4.0 Release](https://github.com/sharenjun/ARTEX-main/releases/tag/v0.4.0)) |
| This fork | [sglogger/ARTEX](https://github.com/sglogger/ARTEX) | Everything below, listed in detail under [Unreleased] in the [CHANGELOG](CHANGELOG.md) |

**New in this fork:**

- Chinese UI texts, prompts and documentation translated to English.
- Graceful task stop and a Docker setup fix.
- Fix for tasks looping for hours while trying to prove a goal (goal contracts are settled by a separate model call, identical proof retries are answered without a new review, and the task pauses for review after five rejected attempts).
- Goal reviews that also work with slow local models (e.g. via Ollama): more time and output tokens for the review, and error texts that keep the planner from going in circles.
- Version pill in the top bar that opens the embedded changelog.
- Dependencies with known vulnerabilities updated (Next.js 16.4.5, `puppeteer-core` 25 for the `api-recon` skill, `klauspost/compress` 1.18.7).
- [Vulnerability intelligence](#vulnerability-intelligence-and-research-agent): agents look up known CVEs for detected versions in NVD, OSV, Wordfence and WPScan, with CISA / ENISA EU / VulnCheck KEV status and EPSS; every source can be switched off, and answers are cached locally.
- [Passive recon and FlareSolverr](#passive-recon-and-flaresolverr): subdomains from certificate transparency (crt.sh) and Shodan, exposed services per IP from Shodan and Censys, without touching the target; an optional FlareSolverr service fetches in-scope pages behind bot-protection challenges.
- [Knowledge base](#knowledge-base): upload your own methodology notes, checklists and playbooks; agents search them with keyword search and, with an embedding model configured, semantic search.
- Researcher agent with web search that main agent and planner can ask research questions, answering with cited sources.
- [Pentest toolset](#pentest-toolset) in the Docker image (nikto, wpscan, nuclei, ffuf, sqlmap, testssl.sh and more, plus SecLists) with a skill that tells the agents how to route each tool through the recording proxy.
- [Projects](#projects-engagements): bundle tasks, chats and findings per engagement, switch the active project in the sidebar, and keep agents inside their project.
- [Professional report](#professional-report-pdf): one click combines findings of several tasks into a PDF with cover page, management summary, scope, methodology and detailed findings (English or German).
- Check intents finish properly: a worker is reminded to save its check result, "Budget exhausted" is only shown when a budget ran out, and intents without a saved result no longer keep a task with proven goals open.
- Update check and one-click update use the releases of this repository.

**Adopted from other ARTEX derivatives** (ported by hand and adapted to this code base, not merged):

- [jiwoochris/artex-global](https://github.com/jiwoochris/artex-global): resolving drifted tool names to the canonical tool; first-run setup token, session invalidation on password change, login throttling and CORS allowlist; report retry, live transcript while SSE is down and the medium-width task list layout; the defense and detection pack under [`detections/`](detections/).
- [neouks/series](https://github.com/neouks/series): a paused task no longer spends its timeout.
- [RuoJi6/ARTEX](https://github.com/RuoJi6/ARTEX): the model approval judge fails closed; the LLM rate limit counts every HTTP attempt, including retries; Go 1.26.10; command interception also matches the decoded string values of a tool input (not only the raw JSON), so dangerous commands can't hide behind JSON-escaped newlines, tabs or quotes; task archiving skips Unix sockets and other non-regular files instead of failing the whole package; `go-mitmproxy` 1.9.5 fixes a nil-pointer panic on a failed upstream SOCKS5 handshake.

**Ideas from [cybersecua/CyberStrikeAI](https://github.com/cybersecua/CyberStrikeAI)** (an independent AI pentest platform written in Go, not an ARTEX derivative; features re-implemented for this code base):

- Per-profile sampling: each LLM profile can set temperature, top_p and top_k (System → LLM). Empty fields are not sent, so existing profiles behave as before. top_k is meant for Anthropic and OpenAI-compatible local gateways such as Ollama or vLLM.
- Passive recon tools (`recon_subdomains`, `recon_host`) on crt.sh, Shodan and Censys, and `flaresolverr_fetch` for pages behind bot-protection challenges, with its own optional Docker Compose service. See [Passive recon and FlareSolverr](#passive-recon-and-flaresolverr).
- A knowledge base for the team's own documents with hybrid keyword and semantic search (`knowledge_search`, `knowledge_read`), without a vector database extension. See [Knowledge base](#knowledge-base).
- Methodology skills per vulnerability class and infrastructure area for the Auto, Pentest and Worker agents: SQL injection, XSS, command injection, other injections (SSTI, NoSQL, LDAP, XPath, CRLF), SSRF, XXE, deserialization, file upload, access control (IDOR/BOLA), CSRF, business logic, API security, network services, Active Directory, cloud exposure and container exposure. Written for ARTEX: tools from the image routed through the recording proxy, read-only proofs, and clear limits on what an agent may do with what it finds.

## Screenshots

| Dashboard (overview / token usage / activity feed) | Task list |
| :---: | :---: |
| ![Dashboard](screenshots/dashboard.png) | ![Tasks](screenshots/tasks.png) |

| Task · execution (conversations / tool calls) | Exploration chain |
| :---: | :---: |
| ![Execution](screenshots/sessions.png) | ![Exploration chain](screenshots/graph.png) |

| Findings | Assets |
| :---: | :---: |
| ![Findings](screenshots/findings.png) | ![Assets](screenshots/assets.png) |

| Asset coverage map (force-directed layout · tested assets highlighted · collapsible nodes) |
| :---: |
| ![Asset coverage map](screenshots/assets_test.png) |

| Traffic recording | Human-in-the-loop conversation |
| :---: | :---: |
| ![Traffic](screenshots/traffic.png) | ![Conversation](screenshots/chat.png) |

| Agent management | LLM configuration |
| :---: | :---: |
| ![Agent](screenshots/agents.png) | ![LLM](screenshots/llm.png) |

| Intercept approvals | Backend logs |
| :---: | :---: |
| ![Intercept](screenshots/intercept.png) | ![Logs](screenshots/logs.png) |


---

## Approval record details

The global "Approval records" page, the in-task "Intercept approvals" tab, and approval cards in conversations can all be expanded to show details. The layout follows
[AegisHook's approval detail component](https://github.com/RuoJi6/AegisHook/blob/main/web/src/components/CallDetail.vue), using ARTEX's own components and theme:

**Model approval (command intercept → model judgment).** Tool calls that match no intercept rule can be judged by an LLM. The judge is asked up to three times, each attempt with its own timeout; an error or an unusable verdict counts as a failure. After the third failure the failure policy applies, which defaults to **escalate to manual approval**, so an outage of the judge model never approves calls on its own. Installations that explicitly saved "Allow" keep it.

## Asset sync (ScopeSentry)

Asset data can be synced directly from [ScopeSentry](https://github.com/Autumn-27/ScopeSentry), so you do not have to collect it twice:

- On the "**Asset sync**" page, enter the ScopeSentry address and API Key to connect the data source;
- Choose the targets and asset types to sync (domains / subdomains / IPs / ports / sites / endpoints…) by **project** or by **task**;
- Import with one click; assets are merged into the company's asset scope and go straight into the ARTEX asset graph for agents to explore.
- Jobs keep running in the background; after leaving or refreshing the page you can check per-type progress, failure reasons, and source records in the history. Interrupted jobs can be resumed, and failed records can be retried on their own.
- Fetched record counts and distinct asset changes are counted separately, and the raw JSON can be downloaded for each item, so partial success is not mistaken for full completion.

## Projects (engagements)

A project bundles everything that belongs to one assignment, so different clients or engagements stay apart:

- **Switch** the active project at the top of the sidebar. Dashboard, Tasks, Chat, Findings (including groups, statistics, exports) and Assets then show only that project; **All projects** shows everything.
- **New tasks and chats** are created in the active project. Chats the system starts itself (reporter, retests, `ask_researcher`) land in the project of their task.
- **Projects page** (Projects in the sidebar): create projects with name, client, period and scope notes; open, edit, archive or reactivate them; delete empty ones; move existing tasks into a project (their findings follow; their category is cleared).
- **Task categories** belong to a project; the same category name can exist in several projects.
- **Assets and traffic** stay one shared store. Inside a project, the asset views show the assets of the project's tasks.
- **Agents stay inside their project:** `list_tasks`, `spawn_task`, `get_task_graph` and the other cross-task tools only see tasks of the project of the chat or task they run in; a spawned task joins that project, and task inheritance only works within a project.
- The **professional report** takes title and client from the active project.

On the first start of 0.7.0 every existing task, chat and category is moved into the project **Standard**, which cannot be deleted or archived. Traffic, LLM recordings, tool runs, approval history and token statistics are not filtered by project yet.

## Professional report (PDF)

**Professional report** on the findings page, and **Professional report (PDF)** in a task's Report tab, combine the findings of one or more tasks into a client-ready document:

- Cover page with title, client, author, date, test period and classification; running header and footer with page numbers.
- Management summary with overall risk, findings by severity and key findings, generated from the findings or written by you (Markdown).
- Scope per task (description, goal, targets, period, status), methodology and severity rating definitions.
- Findings overview and one detailed section per finding, including the reporter's write-up, affected assets and evidence.

Before generating the report you can adjust each finding on its detail page: the **Detailed report** (e.g. recommendations) and your own **Notes** are both editable as Markdown. An edited report is not overwritten by the reporter agent; clear it to let the agent write it again. Notes appear in the report as "Tester notes".

In the dialog you choose the tasks (findings checked on the findings page can be added), a minimum severity, which statuses to leave out (false positives, ignored and duplicates by default), whether duplicate findings are merged through the finding groups, and English or German. Cover details are remembered in the browser.

The PDF is printed on the server by headless Chromium, which the Docker image ships with Playwright. Outside Docker, ARTEX looks for Playwright's Chromium, a system Chromium/Chrome, or the path in `ARTEX_CHROME`; without one, the dialog offers the HTML file, which prints to PDF from any browser. Finding texts are escaped and Markdown is rendered without raw HTML, and the page blocks all network requests, so content taken from a target cannot run in the renderer. API: `POST /api/reports/professional`.

## Vulnerability intelligence and research agent

Agents can check fingerprinted software against public vulnerability databases instead of answering from model memory:

| Tool | Answers | Default agents |
| --- | --- | --- |
| `vuln_lookup` | Known vulnerabilities for a component version: `wordpress_core`, `wordpress_plugin`, `wordpress_theme`, `product` (matched through NVD CPE ranges) or `package` (matched through OSV, needs an ecosystem such as npm, PyPI or Packagist). | Main, Planner, Worker, Pentest, Auto, Researcher |
| `cve_lookup` | Details for CVE/GHSA ids: description, CVSS, CWE, affected ranges, exploit and advisory references. | same |
| `kev_search` | Known-exploited catalog entries by keyword, vendor, product, date added or ransomware use. | same |
| `ask_researcher` | Hands a question to the **Researcher** agent, which searches the web, reads the sources and queries the databases, then answers with cited sources. The run stays visible as a conversation of that agent. | Main, Planner |

Every vulnerability is enriched with its CISA KEV, ENISA EU KEV and VulnCheck KEV listings and its EPSS score, and results are sorted with known-exploited and highest-CVSS issues first. Each result reports per-source status (`ok`, `stale`, `skipped`, `error`, `not_applicable`) and `complete`: an empty list only means "no known vulnerability" when every applicable source answered.

Sources are switched on and off one by one under **System settings → Vulnerability intelligence sources**, where keys are saved and each source can be tested:

| Source | Key | Covers |
| --- | --- | --- |
| NVD | optional (raises the rate limit from 5 to 50 requests per 30 s) | CVEs with CPE version ranges |
| OSV.dev | none | Open source packages, including GitHub advisories |
| CISA KEV, ENISA EU KEV | none | Exploited-in-the-wild catalogs, refreshed every 6 h |
| VulnCheck KEV | required | Extended KEV with exploit links |
| FIRST EPSS | none | Exploit probability |
| Wordfence Intelligence | required (free) | WordPress core, plugins and themes; feed v3, refreshed every 24 h |
| WPScan | required (free plan: 25 requests/day) | WordPress core, plugins and themes |

Everything is cached locally under `data/vulnintel/`: downloaded feeds and every lookup answer (CPE resolution for 7 days, other answers for 24 hours), so restarts don't repeat rate-limited NVD queries. When a source is unreachable, the last cached answer is used and its status is `stale`; entries older than 30 days are removed. The settings card shows the cache size and can clear it; the **Test** button always asks the source itself.

Lookups go through the web search egress proxy when one is set, never through the traffic recording proxy. The Researcher agent is created once on startup with web search enabled; its prompt, tools and run budget can be changed under **System → Agents**.

## Passive recon and FlareSolverr

Agents can collect reconnaissance data from third parties before they send a single packet to the target:

| Tool | Answers | Default agents |
| --- | --- | --- |
| `recon_subdomains` | Host names under a domain from certificate transparency (crt.sh) and Shodan DNS data, with the sources that know each name, wildcard certificate names and the DNS records Shodan saw. | Main, Planner, Worker, Pentest, Auto, Researcher |
| `recon_host` | For up to 10 public IPs: open ports, banners, products and versions, TLS names, hosting organisation and CVE tags from Shodan and Censys, merged per port. CVE tags are unverified leads; detected versions go to `vuln_lookup`. | same |
| `flaresolverr_fetch` | Loads an in-scope page behind a bot-protection challenge (Cloudflare and similar) in FlareSolverr's browser and returns the HTML, the cookies (such as `cf_clearance`) and the browser's user agent, so the agent can continue with curl through the recording proxy. | Worker, Pentest, Auto |

Sources are set up under **System settings → Recon sources**, where each one can be switched off and tested:

| Source | Credential | Notes |
| --- | --- | --- |
| crt.sh | none | Free and slow; the client keeps to 5 requests per minute and retries on overload (502/503/504). |
| Shodan | API key | IP lookups cost no credits. Domain lookups cost one query credit per page and need a membership or paid API plan. |
| Censys | Personal access token, optionally `token:organization-id` | Censys Platform API. Free accounts can use host lookups (one credit each, 100 credits a month); paid accounts add their organization id. The legacy Search v2 API is not supported. |
| FlareSolverr | Service URL, e.g. `http://flaresolverr:8191` | Self-hosted. With Docker Compose: `docker compose --profile flaresolverr up -d`. The port is not published, because FlareSolverr has no authentication. |

Lookups go through the web search egress proxy when one is set, never through the recording proxy, and answers are cached under `data/recon/` for 24 hours; an unreachable source falls back to its cached answer (status `stale`). Results report per-source status and `complete`, as the vulnerability tools do.

`flaresolverr_fetch` refuses URLs that the global or task block rules match or that fall outside the task's allowlist; if the rules can't be loaded, it refuses the fetch. FlareSolverr's browser reaches the target through the global egress proxy, so the clearance cookie is bound to the same exit IP as the rest of the traffic (proxy credentials are passed through a short-lived FlareSolverr session). The fetch itself is not recorded by the traffic proxy, and FlareSolverr reports no real status code or response headers. Captcha challenges are not solved.

## Knowledge base

Under **System → Knowledge** you keep documents the agents should know: methodology notes, checklists, playbooks, a client's rules of engagement, lessons learned. Add them as Markdown or plain text (paste or import a `.md`/`.txt` file, up to 2 MB each), tag them, and switch single documents off without deleting them. ARTEX ships no documents of its own.

| Tool | Does | Default agents |
| --- | --- | --- |
| `knowledge_search` | Returns the best-matching sections for a query, optionally limited to documents with given tags. Each hit says whether it matched by keyword, by meaning or both. | Main, Planner, Worker, Pentest, Auto, Researcher |
| `knowledge_read` | Reads consecutive sections of one document, for the context around a hit. | same |

Documents are split at their headings into sections of roughly 1,200 characters; code blocks are kept whole, and every section remembers its heading path. Keyword search uses PostgreSQL full-text search and understands `"phrases"`, `OR` and `-exclusions`. Semantic search is optional: enter an OpenAI-compatible embeddings endpoint (OpenAI, Ollama, vLLM, LiteLLM, LM Studio) with its model, for example `http://ollama:11434/v1` and `nomic-embed-text`. Sections are then embedded in the background, the vectors are stored in PostgreSQL and compared in memory (no pgvector needed), and both rankings are merged by reciprocal rank fusion. If the endpoint fails, search falls back to keywords and says so. Changing the model or endpoint re-embeds everything automatically; **Re-embed all** forces it.

Document text is sent to the embeddings endpoint, so use a local model for confidential material. The endpoint is called directly, without a proxy. API: `GET /api/knowledge`, `POST /api/knowledge/docs`, `GET`/`PUT`/`DELETE /api/knowledge/docs/{id}`, `POST /api/knowledge/search`, `POST /api/knowledge/reembed`, `GET`/`PUT /api/settings/knowledge`, `POST /api/settings/knowledge/test`.

## Pentest toolset

The Docker image ships a curated Kali-style toolset that the agents call through their Bash tool. The skill [`pentest-tools`](skills/pentest-tools/SKILL.md) tells them which tools exist, which flags route each tool through the traffic recording proxy (many tools ignore `HTTP_PROXY`), which TLS analysers must stay off the proxy, and conservative rate limits. It is visible to the Auto, Pentest and Worker agents by default; other agents can enable it under **System → Agents**.

| Area | Tools |
| --- | --- |
| Subdomains / DNS | subfinder, amass, dnsx, dnsrecon |
| Ports / services | nmap, naabu, masscan |
| HTTP probing and fingerprinting | httpx (ProjectDiscovery), whatweb, wafw00f |
| Crawling and URL history | katana, gau |
| Content and parameter discovery | ffuf, feroxbuster, gobuster, arjun |
| Vulnerability scanners | nuclei (templates included), nikto, wapiti, wpscan |
| Injection | sqlmap, dalfox, commix |
| TLS | testssl.sh, sslscan, sslyze, tlsx |
| Auth and tokens | jwt_tool, hydra, cewl |
| Out-of-band, secrets | interactsh-client, trufflehog |
| Windows / internal | impacket, enum4linux-ng, smbclient, nbtscan, ldapsearch, snmpwalk, onesixtyone |

A curated SecLists subset (web content, API, CMS, DNS, fuzzing and credential lists) lives in `/usr/share/seclists`. Versions are pinned in [`docker/pentest-tools.sh`](docker/pentest-tools.sh); bump them there and rebuild the image. `--build-arg ARTEX_PENTEST_TOOLS=false` builds the image without the toolset. The prebuilt binaries (Releases) don't install anything: on a host without the tools, install them yourself (on Debian bookworm the script can be run as root) or use the Docker image.

The approval gate still reviews every command. Bring your own API keys where a tool supports them, e.g. `wpscan --api-token`, or subfinder/amass provider keys in `~/.config`.

---

## Installation

> Requires a **PostgreSQL** database; exploration needs an **LLM** configured (`ANTHROPIC_API_KEY` or `OPENAI_API_KEY`, or configure it in the UI).

### Release artifacts and platform support

The default Docker Hub image is `dgddw/artex`:

- Stable releases provide both a version tag (e.g. `vX.Y.Z`) and `latest`; pre-releases only push the version tag and never overwrite `latest`.
- Every image tag is a multi-arch manifest containing **Linux AMD64 / ARM64**; Docker picks the host architecture automatically, so `--platform` is not needed.
- `docker-compose.yml` does not pin an architecture either. In `.env`, use `ARTEX_IMAGE` to set a custom repository and `ARTEX_TAG` to pin a version.

```bash
docker pull dgddw/artex:latest
# inspect the architecture manifest of a tag:
docker buildx imagetools inspect dgddw/artex:latest
```

GitHub Release packages are named `artex-X.Y.Z-<os>-<arch>.zip`; each contains the binary with the embedded frontend, the supervisor start script for that OS, `skills`, the example configuration, and the README:

| OS | Architecture | File suffix |
| --- | --- | --- |
| Linux | AMD64 / ARM64 | `linux-amd64.zip` / `linux-arm64.zip` |
| macOS | AMD64 / ARM64 | `darwin-amd64.zip` / `darwin-arm64.zip` |
| Windows | AMD64 | `windows-amd64.zip` |

Each Release includes a `SHA256SUMS` covering these five zips. Download the packages and the checksum file into the same directory to verify them:

```bash
sha256sum --check SHA256SUMS  # Linux; needs all five packages of the same version
shasum -a 256 -c SHA256SUMS  # macOS; needs all five packages of the same version
```

If you only download your own platform, check just the matching line from the checksum file; on Windows, compare `Get-FileHash <package.zip> -Algorithm SHA256` with the corresponding value.

Before releasing, maintainers must set the GitHub repository secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` (with push access to the target repository). The repository variable `DOCKERHUB_IMAGE` can override the default image repository. Pushing a `vX.Y.Z` or `vX.Y.Z-rc.1` tag triggers a release; CHANGELOG must contain non-empty notes for that version, which become the Release body. `doc/` and `docs/` are kept locally only and are not committed; CI rejects commits that track either directory. The pipeline verifies the test layout, Linux database race regressions, Windows compatibility, and the frontend, then builds all five platforms, checks the zips, pushes and inspects the dual-arch image, and creates the Release only after everything passes. Locally, `ARTEX_BUILD_VERSION=vX.Y.Z ./build.sh --release` produces all packages and the checksum file.

### Option 1: one-click install script (recommended)

```bash
git clone https://github.com/sglogger/ARTEX.git
cd ARTEX
./install.sh
```

The script detects / installs Docker, then lets you choose **① all Docker** or **② build and run locally**:

- **① All Docker**: enter a Postgres password (press Enter for a random one) → `.env` is written automatically → `docker compose up -d`.
- **② Run locally**: choose a database (connect to an existing one / start one with Docker) → generate `config.json` → build a single binary with embedded frontend using `go` → start.

Once installed, open **http://localhost:8787**. On first visit, `/setup` asks for the **setup token** and the admin password. The token is printed only to the server log (`docker compose logs artex | grep "Setup token"`, or the console of `./start.sh`), so whoever merely reaches the port cannot claim the admin account. For headless setups, `ARTEX_SETUP_TOKEN` pins the token and `ARTEX_ADMIN_PASSWORD` initialises the password directly. The port listens on `127.0.0.1` by default; set `ARTEX_BIND=0.0.0.0` in `.env` (Docker) or pass `-addr :8787` to serve other hosts, ideally behind the HTTPS reverse proxy below. Changing the password logs out all other sessions.

### Option 2: Docker Compose (manual)

```bash
git clone https://github.com/sglogger/ARTEX.git
cd ARTEX
cp .env.example .env          # set POSTGRES_PASSWORD, optionally ANTHROPIC_API_KEY
docker compose up -d          # pulls the dgddw/artex image + postgres
# → http://localhost:8787
```

The image already includes common tools (ripgrep/curl/vim/npm) and the [pentest toolset](#pentest-toolset); `./skills` and `./data` are persisted through bind mounts.

Remote MCP servers can use `http` (Streamable HTTP) or `sse` (legacy SSE) in the system settings.
Legacy SSE servers usually open the event stream with `GET /sse` and then accept JSON-RPC requests at
the `/message?sessionId=...` URL returned by the server; set the URL to `/sse` and fill in the request header as
`Authorization=Bearer <token>`.

### Option 3: download prebuilt binaries (Releases)

Download the zip for your platform from [Releases](https://github.com/sglogger/ARTEX/releases); it unpacks to `artex` + `start.sh` (`start.bat` on Windows) + `skills/` + `config.example.json`:

```bash
cp config.example.json config.json   # fill in the database connection
./start.sh                           # → http://localhost:8787
```

> Start with `start.sh` / `start.bat` instead of running `./artex` directly. It is a supervisor script: when the program exits, it decides from the exit code whether to restart it, and **the [one-click update in the UI](#option-1-one-click-update-in-the-ui-recommended) relies on it to swap in the new binary**. If you run `./artex` directly, it will not be restarted after an update.
> To keep it running in the background: `nohup ./start.sh >artex.log 2>&1 &`.

### Option 4: build a single binary from source

```bash
# 1) static frontend export
cd web && npm ci && npm run build:static && cd ..
# 2) copy into the embed directory
cp -r web/out server/webui/dist
# 3) build (only -tags embedui embeds the frontend)
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

### Option 5: build cross-platform Release archives

`build.sh` first builds and embeds the frontend, then strips debug information with the Go linker and packs the release files into zips. Release mode produces zips for Linux amd64/arm64, macOS amd64/arm64, and Windows amd64 by default:

```bash
./build.sh --release
# output: dist/artex-<version>-*.zip
```

UPX self-extracting binaries can be incompatible with some Linux kernels, virtualization environments, or security policies, so UPX is off by default. Use `ARTEX_TARGETS` to customize targets; once you have confirmed the target environment is compatible, pass `--upx` explicitly to shrink the binary further:

```bash
ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

---

## Upgrading

The running version is shown as a pill in the top bar; click it to read the changelog of exactly that build (embedded from [`CHANGELOG.md`](CHANGELOG.md)). Local builds show the release they are based on, e.g. `v0.9.0 · local`.

> **Upgrading from 0.4.x to 0.5.x:** the port now binds to `127.0.0.1` by default. Set `ARTEX_BIND=0.0.0.0` in `.env` (Docker) or pass `-addr :8787` if ARTEX must stay reachable from other machines. Everyone has to log in once more after the upgrade. See the upgrade notes in the [CHANGELOG](CHANGELOG.md).

> Upgrades only replace the program, never the data: the Postgres volume `pgdata`, `./data` (jwt.key / SQLite, etc.), and `./skills` are all kept. **Database migrations do not need to be run by hand** — every time `artex` starts it idempotently reruns `schema.sql` (including `ADD COLUMN` / `CREATE INDEX IF NOT EXISTS`), i.e. "restart to migrate". Backing up `./data` and the database before upgrading is still recommended.

### Option 1: one-click update in the UI (recommended)

On the **System settings** page (sidebar "System settings" → `/system/settings`), the **Version and updates** card lets you check for and install new versions without logging in to the server.

After you click "Update": the release package for the current platform is downloaded → checked against the Release `SHA256SUMS` → the new binary is smoke-tested with `-h` → staged as `artex.new` → the program exits and `start.sh` / `start.bat` restarts it to complete the swap. The page waits for the new version to come up and then refreshes.

- **A failure never leaves a broken program**: if verification or the smoke test fails, the staged file is discarded and the current version keeps running; if the swapped-in version fails to start 3 times in a row, it automatically rolls back to `artex.old` (the failed binary is kept as `artex.failed` for troubleshooting).
- **You can roll back at any time**: the previous version is kept as `artex.old`, and the card has "Roll back to previous version". Note that the database schema is not rolled back.
- **Updating interrupts running tasks** — an update is a restart, so do it while idle.
- **Development builds cannot be updated**: updates are disabled when the version is `dev` or a `git describe` string with a suffix, so a release does not overwrite a locally debugged binary.
- **In Docker only the program is replaced, not the image**: toolchains in the image such as playwright / nmap are not upgraded, and after `docker compose up -d` recreates the container it falls back to the version bundled with the image. To upgrade the image too, still use `docker compose pull artex && docker compose up -d artex`.
- If GitHub can only be reached through a proxy, configure the **global proxy** on the same page; the update path uses it. Updates are downloaded only from GitHub domains, and HTTPS is enforced.

### Option 2: one-click update script

```bash
cd ARTEX
./update.sh
```

The script optionally runs `git pull` to fetch the latest code, then lets you choose **① Docker update** or **② local build update** (matching `install.sh`):

- **① Docker**: optionally specify the target image tag (Enter keeps `ARTEX_TAG` from `.env`, default `latest`) → `docker compose pull` → `docker compose up -d` (restarting on the new image migrates automatically).
- **② Local**: rebuild the static frontend → rebuild `./artex` (restart the process afterwards for it to take effect).

### Option 3: Docker Compose (manual)

```bash
cd ARTEX
git pull                       # update compose / scripts (optional)
# pin a version: set ARTEX_TAG=v0.2.0 in .env; latest is used otherwise
docker compose pull artex
docker compose up -d artex     # restart on the new image → schema migrates automatically
docker image prune -f          # remove old images (optional)
```

### Option 4: prebuilt binaries (Releases)

Download the new zip from [Releases](https://github.com/sglogger/ARTEX/releases), stop the old process, overwrite `artex` and `skills/` (keep your `config.json` and `data/`), and restart:

```bash
cp -r <unpacked-dir>/skills ./ && cp <unpacked-dir>/artex ./
./start.sh
```

### Option 5: build from source

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
# restart ./start.sh
```

---

## Configuration

**Database** (`config.json`, or override with the `ARTEX_PG_DSN` environment variable):

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM**: `export ANTHROPIC_API_KEY=sk-...` (or `OPENAI_API_KEY`), or fill it in on the "LLM configuration" page in the UI.
Optional: `ARTEX_LLM_PROVIDER` / `ARTEX_LLM_MODEL` / `ARTEX_LLM_BASE_URL` / `ARTEX_LLM_PROXY`.

**Access and first-run protection** (environment variables):

| Variable | Purpose |
| --- | --- |
| `ARTEX_BIND` | Host address `docker-compose.yml` publishes port 8787 on (default `127.0.0.1`; `0.0.0.0` for other machines). Outside Docker use `-addr`. |
| `ARTEX_SETUP_TOKEN` | Pins the first-run setup token instead of a random one printed to the log (this value is never logged). |
| `ARTEX_ADMIN_PASSWORD` | Initialises the admin password at startup without `/setup` (8–72 bytes); ignored once a password exists. |
| `ARTEX_CORS_ORIGINS` | Comma-separated browser origins allowed to call `/api` cross-origin (default: `next dev` on port 5173; `*` allows all). The embedded UI is same-origin and needs none. |
| `ARTEX_CHROME` | Chromium/Chrome binary used to print the professional report to PDF (default: Playwright's Chromium, then a system install). |

**Concurrency**: the number of work agents per task is configured in "System settings" (default 3).

**Common flags**: `./start.sh -addr :8787 -proxy :8788` (`-addr` for frontend+API, default `127.0.0.1:8787` = local only; `-proxy` for the traffic recording proxy). The start script passes flags through to `artex` unchanged.

### Reverse proxy deployment (HTTPS / only 443 exposed)

The frontend and the API/SSE are all served from the same backend port (default `:8787`), and the live activity feed uses the **same origin** by default, so **`NEXT_PUBLIC_SSE_BASE` does not need to be set**; expose only 443 publicly and keep 8787 internal. Since the backend binds `127.0.0.1:8787` by default, a proxy on the same host can reach it unchanged; finish the initial `/setup` before making the instance public.

SSE is a long-lived connection with continuous pushes, so the reverse proxy **must disable buffering**; otherwise the browser connects but never receives events (the activity feed keeps spinning; the task console falls back to polling the transcript every 2 seconds, so it stays usable but slower). Nginx example:

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;

        # SSE essentials: buffering off, long timeout, HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

> Set `NEXT_PUBLIC_SSE_BASE` at **build time** only when SSE must use a different origin than the page (e.g. a separate subdomain); the variable is baked into the static bundle during `next build`, so setting it at container runtime has no effect.

---



## Development

### Merging duplicate findings and unified reports

The findings page shows "By finding" by default. Within one task, the reporter groups findings into a folder after confirming from the target, endpoint parameters, permission boundary, root cause, and verification evidence that they are the same real defect; having the same type or name alone is never grounds for automatic merging. Findings with different severities can still be the same vulnerability. A folder's `C/H/M/L` counts are based on the original records, e.g. `0/1/1/1`; distinct-vulnerability statistics use a separately assessed unified severity and show "Awaiting assessment" until it has been assessed. Original submissions, ratings, statuses, reports, and evidence are never overwritten.

Click the arrow to expand the original records, and click the folder title to see the unified report, the original records, and the merge history. When findings are clearly the same defect, the agent merges them and writes the report automatically, without manual approval; when evidence is insufficient, separate reports are kept, and suspected-duplicate suggestions are only for optional later review and do not block report generation. After a correction with "Confirm merge", a unified report is queued automatically; if the reporter is unavailable, the merge is kept and the UI states clearly that the report has not been queued. Once rejected or removed, those relationships are never merged automatically by the agent again. Removing a member does not delete the original finding; when fewer than two remain, the folder is dissolved and its history kept. Finding groups of inherited tasks stay read-only.

New submissions get their own report from the existing reporter, which also checks for duplicates. The first upgrade adds the reporter's merge tools and operating guidance while keeping custom prompts and trigger settings; deleted or disabled reporters are not recreated or enabled. History is not scanned automatically: expand and select original records, click "Organize selected", and the work is queued per task, with run records and failure details available. A folder's details can regenerate the unified report; this needs an enabled reporter with a usable model. Judging and writing consume model tokens; candidate lookup returns paginated summaries first and detailed evidence is read on demand, and targets are never probed again.

After members, reports, or evidence change, the unified report is marked as needing an update, and writes are checked against the version actually read. Exports default to one unified report per group plus the unmerged records, and "Include original sub-reports" can be ticked; when a unified report has not been generated or is stale, the export includes a clear note and all original material. The "Raw reports", "Grouped by task", and "By asset" views remain available. Upgrades use the same idempotent database migration at startup; no separate SQL needs to be run.

"Organize selected" and the organize status after a correction are marked "Completed" only when the agent finished normally, the selected separate reports were actually saved with matching evidence versions, and the affected unified reports were actually saved with matching group versions. Missing or stale reports, model failures, stops, and deleted source tasks all show a failure reason; suspected-duplicate suggestions that have not been reviewed do not affect the completion status.

Development regressions use the overlay runner for the in-package `tests/` directories (a plain `go test ./...` does not load these tests), and the database must be a separate temporary PostgreSQL, never the production database:

```bash
export ARTEX_PG_DSN="postgres://postgres:artex_test@localhost:5432/artex_test?sslmode=disable"
go run ./tests/run.go ./agent ./db ./server -run 'TestFindingCase|TestFindingWorkflow|TestReportFinding|TestRetest|TestFindingGroups|TestDeepenFinding|TestInheritedActivity|TestConversationListRunningState|TestMerge|TestFinalTrigger|TestTaskContext' -count=1
go run ./tests/run.go --all -run '^$' # compile all tests of the main module and norma
cd web && npm ci && npm test && npm run build
```

The GitHub Actions `finding-case-regression` job provides an isolated PostgreSQL, `-race` checks for the paths above, and a frontend build. The results of this verification and pre-existing baseline failures are in [CHANGELOG.md](CHANGELOG.md). CodeGraph is used to check call relationships and change impact; it does not replace regression tests, and the merge judgment and report quality of real models still need separate acceptance on authorized data.

### Manual finding retest

The "Retest" tab in task details lets you page through and select this task's findings, view past verdicts and evidence, and start a retest manually. After starting, the current tab stays open and shows a spinner and "Retesting"; once a fix is confirmed, the finding status is updated accordingly.

Click "Retest" in a row's action area in the findings list, or "Start retest" in the "Finding retest" section of the finding details, and fill in an optional fixed version, test conditions, or limitations; the system creates a separate retest agent conversation and keeps the current page open. The flat list, the by-task grouping, and the asset view all offer this entry point; while a retest runs it shows a spinner and "Retesting", you can click through to the corresponding conversation, and it returns to "Retest" when finished. A retest does not need the original scan task to be restarted. Verdicts are "Still reproducible", "Fixed", or "Inconclusive", and each run's verdict, evidence, and conversation link are kept in the finding details.

On first startup the new backend seeds an editable "Finding retest" (`retester`) agent, whose prompt, LLM, run budget, and tools can be configured in agent management. It uses its bound LLM by default, or the globally active configuration if none is bound. When a retest conversation completes successfully with the verdict "Fixed", the finding's handling status is changed to "Fixed" automatically; running, failed, stopped, or other verdicts keep the original status. Original evidence and reports are always kept. You can also pick "Fixed" manually in the status drop-down. While a finding is being retested, the existing conversation is reused; after a stop, failure, or service restart a new retest can be started.

In this version, retest history is viewed through finding details and conversations; it is not yet included in finding report exports or task archive packages, and is not automatically linked to traffic captures. Demo mode only generates clearly labeled simulated records and never sends requests to real targets.

### Local run and tests

```bash
./dev.sh    # backend (127.0.0.1:8787) + traffic proxy (:8788) + frontend next dev (:5173) → http://localhost:5173
```

- Backend: `go run ./cmd/artex` (without `-tags embedui` the frontend is not embedded)
- Frontend: `cd web && npm run dev` (`/api` is proxied to the backend, with hot reload)
- Go main module tests: `go run ./tests/run.go`; main module + norma: `go run ./tests/run.go --all`
- Specific packages / race: `go run ./tests/run.go -race ./sidequestion ./db ./server -run TestSide -count=1`
- Frontend tests: `cd web && npm test` (Node.js 22.6+, using built-in TypeScript type stripping)
- Release script tests: `python tests/build_test.py` (needs Bash; simulates the Go build and actually verifies zip contents and SHA256)
- See [`tests/README.md`](tests/README.md) for test directory and entry point details. Go test files live in each package's `tests` subdirectory and must go through the overlay entry point; a plain `go test ./...` does not load them.
- Mock preview (no backend): `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`
- Detection rule tests: `detections/tests/run-all.sh` (Docker only; the same eight suites and three gates as the `detections` CI workflow). Optional pre-commit hook: `pip install pre-commit && pre-commit install`.

---

## Defense and detection

[`detections/`](detections/) contains material for **defenders** of systems that may be targeted by autonomous AI attack tools like ARTEX, or hosts where ARTEX may have run without authorization:

- [Defense guide](detections/DEFENSE.md): how an autonomous agent attack differs from a scanner, observable fingerprints, hardening, detection patterns and an incident response summary.
- Deployable [Sigma](detections/sigma/) and [Suricata](detections/suricata/) rules, a [MITRE ATT&CK layer](detections/attack/), an [indicator list](detections/indicators/) (CSV and MISP) and a read-only [host triage script](detections/triage/).
- Reproducible [tests](detections/tests/) that prove the rules fire and that every indicator still matches this repository's source. See [`detections/CONTRIBUTING.md`](detections/CONTRIBUTING.md) when changing a fingerprint (User-Agent, guard marker, ports, CA file name, schema).

---

## System architecture

ARTEX is an **autonomous penetration testing system driven by multiple LLM agents**: a monolithic Go backend (with the Next.js frontend embedded) + PostgreSQL, with agent capabilities provided by the [`norma`](https://github.com/Autumn-27/norma) SDK (`agentcore` / `tool` / `permission` / `harness` / `memory` / `transcript`). At its core is a **dual-graph architecture**, plus two autonomy mechanisms built around it: **process-level information exchange between workers** and **a planner todo list shared across rounds that keeps attack chains stable**.

### Overall layers

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (embedded in a single binary via go:embed)"]
    UI["Dashboard · Tasks · Assets · Coverage map · Traffic · Workspace · System settings"]
  end
  subgraph SRV["server (Go net/http)"]
    API["REST /api/* · JWT auth · SSE"]
    ENG["engine scheduling loop"]
    MGR["Manager · task/engine/store lifecycle"]
  end
  subgraph AG["agent (norma SDK)"]
    GO["goals · goal decomposition + scope extraction"]
    PL["planner · (sole intent producer)"]
    WK["worker ×N"]
    MA["mainagent · human in the loop"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset graph · assets / companies / task_scope"]
    EGRAPH["Exploration graph · exploration_nodes / anchors / activity"]
  end
  subgraph SUB["Supporting subsystems"]
    PROXY["Traffic recording proxy · MITM + CA audit trail"]
    GUARD["guard / intercept · tool approval gate"]
    ENR["enrich · async DNS / HTTP enrichment"]
    EXT["MCP · skills · memory · report"]
  end

  UI -->|HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK -->|"Bash / HTTP fully recorded"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

| Layer | Responsibility |
| --- | --- |
| **Frontend** | Next.js static export embedded into the single binary with `go:embed`; visualizes tasks/assets/exploration chains/coverage map and hosts the human-in-the-loop conversation |
| **server** | `net/http` routing + JWT auth + SSE; `Manager` owns the lifecycle of tasks, engines, and DB stores |
| **engine** | One `plannerLoop` + N worker goroutines per task; intent claiming, timeout/pause/drain |
| **agent** | goals / planner / worker / mainagent; `ToolSet` exposes the two graphs as LLM tools |
| **db** | Postgres persistence of the two graphs (pgx); the schema is embedded with `go:embed` and created idempotently on every start |
| **Supporting** | Recording MITM proxy, approval gate, async enrichment, MCP/skills/memory/reports |

### Dual-graph architecture: exploration graph + asset graph

The system splits "**what the target is**" and "**how far it has been tested**" into two independent graphs connected through anchors:

- **Asset graph (global, shared)**: a single source of truth for assets, shared across tasks. Nodes are `root_domain / subdomain / ip / service / app / endpoint` and belong to a company; the domain → subdomain → service → endpoint parent relations and dedup keys are all computed by code, and agents only submit raw information.
- **Exploration graph (per task)**: the "thinking and progress" of one task. Nodes are `goal / intent / fact / finding / hint`, connected into a **lineage chain** by edges such as `spawns / derived_from / yields / proves`, answering "which facts this direction derives from and what it produced".
- **The two graphs are linked through anchors**: `exploration_anchors(node_id, asset_id)` anchors intents/facts/findings to concrete assets, so you can see from an "exploration direction" which assets it targets, and from "an asset" which intents tested it in this task and which facts they produced. This also powers **asset test coverage** and the **asset coverage map** (in-scope assets + tested ones highlighted).

```mermaid
flowchart LR
  subgraph EG["Exploration graph (per task · progress chain)"]
    direction TB
    G["goal"]
    I1["intent A"]
    F1["fact"]
    I2["intent B"]
    FD["finding"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["Asset graph (global, shared · source of truth)"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

> Division of labor: the **planner** reads the state of the exploration graph, judges the goal, and only dispatches **intents** into the frontier when there is a new uncovered direction; a **worker** claims **one intent**, executes it with real tools, writes new assets/facts/findings back into the two graphs, and then stops. The asset graph is shared fact; the exploration graph is each task's progress chain.

### Engine and intent lifecycle (the loop of one exploration)

The engine is an **event-driven** loop: any graph change wakes the planner, the planner dispatches intents, workers claim and execute intents and write back, and the write-back triggers the next round — until the goal is proven (`prove_goal`).

A task timeout counts from the first real run. Pauses do not spend it: the pause start is saved (`paused_at`), resuming moves the deadline by the pause length, and a paused task is never ended by its timeout.

Every goal is judged against a saved contract: `outcome` (an actual result must be obtained) or `inspection` (the listed `required_checks` must be completed). The goal decomposer saves it at task start; if decomposition fails it is retried, and a goal still without a contract gets one from a separate, tool-free model call at the start of the next planning round, so the planner never defines the contract it is proven against. Two brakes keep a task from spending tokens on proofs that cannot succeed: `prove_goal` does not review the same goal/evidence versions again once they were rejected, and after five consecutive rejected proof attempts on one goal the task is paused for review with the last reason (resume to continue). Independently, three planning rounds without new evidence and no work in flight also pause the run.

```mermaid
sequenceDiagram
  autonumber
  participant EV as Graph change debounce
  participant P as planner
  participant FR as frontier intent queue
  participant W as worker
  participant PX as Recording proxy
  participant DB as Two graphs + activity

  EV-->>P: Wake up
  P->>DB: Read state (graph_overview prefetch + coverage/scope)
  P->>FR: Dispatch 0..N intents (with asset_ids)
  Note over P,FR: Most wake-ups dispatch 0 — no new direction, done
  W->>FR: claimNext claims one intent
  W->>DB: Load the raw assets of the intent's asset_ids as initial information
  W->>PX: Real tool execution (Kali / Bash / HTTP)
  PX-->>W: Response (fully recorded + CA verification)
  W->>DB: Write back fact / asset / finding + per-step activity
  DB-->>EV: Graph change
  EV-->>P: Wake up again (loop)
```

### Process-level information exchange between workers

In a deep exploration, many valuable observations (an error message, a piece of a response, a hidden parameter) show up in one worker's **execution process** without necessarily being written down as a formal fact. To avoid duplicated work and let workers along a chain build on each other, workers can **search the processes of other work items**:

- `search_all_worker_traces(q)`: keyword search across **the execution processes of other work items in this task** (steps of the worker's own intent are excluded automatically); hits carry an `intent_id`;
- `list_worker_traces` / `get_worker_trace(intent_id, step_ids=[…])`: first see which work items have run, then fetch the full content of specific steps of one work item to exchange details.

So even when the exploration graph has no corresponding fact yet, later workers can reuse observations from other workers' processes — **information flows between workers at the granularity of "execution processes"**, while the boundary stays the same (each worker still only does the one intent it claimed).

```mermaid
flowchart LR
  WA["worker A (intent #12)"] -->|"per-step activity"| ACT[("Exploration graph · activity process store")]
  WB["worker B (intent #34)"] -->|"per-step activity"| ACT
  WC["worker C (intent #56)"] ==>|"1) search_all_worker_traces(q)"| ACT
  ACT ==>|"2) hits in A/B steps (own steps excluded)"| WC
  WC ==>|"3) get_worker_trace(id, step_ids)"| ACT
  ACT ==>|"4) full process content returned"| WC
```

### Planner todo list shared across rounds → stable attack chains

Real attack chains are often **multi-step sequences with dependencies** (e.g. find an injection point → obtain credentials → move laterally → escalate privileges), and dispatching all of them in parallel at once only creates chaos. The planner therefore keeps a **planning todo list that is retained per task and shared across wake-ups**:

- The planner is event-driven — it wakes up whenever the graph changes, but **every wake-up is a fresh conversation**; the shared todo list lets it **record a serial exploitation chain once** and then **dispatch intents step by step according to dependencies** over later rounds, instead of laying out the whole chain up front in a single round;
- Each round only dispatches an intent for the next step whose prerequisites are done and whose required facts already exist, and updates the list as progress is made (marking steps satisfied by facts as done).

```mermaid
flowchart TB
  subgraph TODO["Shared todo list (retained per task · persists across wake-ups)"]
    direction LR
    T1["1 injection point · [done]"]
    T2["2 obtain credentials · [in progress]"]
    T3["3 lateral movement · [waiting on prerequisite]"]
    T4["4 privilege escalation · [waiting on prerequisite]"]
    T1 -.prerequisite met.-> T2 -.-> T3 -.-> T4
  end
  R1["Wake-up 1 · dispatch intent ①"] --> T1
  R2["Wake-up 2 (① produced a fact) · dispatch intent ②"] --> T2
  R3["Wake-up 3 (② produced a fact) · dispatch intent ③"] --> T3
```

As a result, attack chains still **advance steadily, without repetition or misordering**, in an "event-driven + stateless conversation" environment — this is what lets ARTEX complete multi-step exploitation chains autonomously.

---

## References

https://github.com/oritera/Cairn


## License and disclaimer

### License

This project is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**; see the [LICENSE](LICENSE) file in the repository root for the full terms.

This means anyone may freely use, modify, and distribute this project, but **derivative works must also be open-sourced under AGPL-3.0**; in particular, **if you modify this project and provide it to users over a network (e.g. deployed as an online service), you must also make the complete corresponding source code available to those users**.

> ⚠️ **Important**: the license itself does not restrict how the software is used. The "Usage restrictions" and "Disclaimer" below are additional terms and a formal statement from the author to users; please be sure to follow them.

**ARTEX is intended only for personal learning, code study, and local technical validation, and must not be used to run actual tests against any online system or website.**

### Permitted use

- Only for **reading, learning from, and studying the source code of this project**, and for validating technical principles in an **isolated local environment**;
- Suitable for non-offensive purposes such as personal learning, academic research, and code review.

### Prohibited use

- **Using this tool to scan, probe, exploit, or attack any website, online service, or networked system is strictly prohibited** (whether or not authorized, and whether or not the assets are your own);
- Using this tool for any actual penetration test, red-versus-blue exercise, or production environment is strictly prohibited;
- Using this tool for illegal intrusion, data theft, extortion, denial of service, or any destructive or criminal activity is strictly prohibited;
- Using this tool for anything that violates the laws and regulations of your country/region is strictly prohibited.

### Compliance responsibility

Users must comply with all laws and regulations of their country/region on cybersecurity, data protection, and computer crime (in mainland China, including but not limited to the Cybersecurity Law, the Data Security Law, the Personal Information Protection Law, and related judicial interpretations). **All legal liability and consequences arising from the use of this tool are borne solely by the user.**

### Disclaimer

This project is provided "AS IS", without any express or implied warranty. The author and contributors are not liable for any direct or indirect loss, data loss, system damage, or legal dispute caused by the use of this tool (whether used properly or not). **By downloading, installing, or using this project, you confirm that you have read, understood, and agreed to all of the above terms.**
