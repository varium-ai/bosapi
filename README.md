<p align="center">
  <a href="https://bosapi.net/" title="BOS API — Open-Source Self-Hosted Enterprise AI Gateway">
    <img src="assets/readme/banner.png" width="1200" alt="BosAPI — Your enterprise AI gateway, self-hosted. Keep upstream API keys and official OAuth subscriptions on your servers, issue scoped team keys, redact secrets in memory, and audit usage.">
  </a>
</p>

<h3 align="center">The open-source, self-hosted AI gateway for engineering teams and coding agents.</h3>

<p align="center">
  Keep upstream provider keys and official OAuth subscriptions on your own server.<br>
  Issue quota-controlled team keys, redact accidental secrets in prompts, and track real token usage with <strong>0% markup</strong>.
</p>

<p align="center">
  <a href="https://github.com/varium-ai/bosapi/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/varium-ai/bosapi/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI" alt="CI Status"></a>
  <a href="https://github.com/varium-ai/bosapi/releases/latest"><img src="https://img.shields.io/github/v/release/varium-ai/bosapi?style=flat-square&color=2563eb" alt="Latest Release"></a>
  <a href="https://github.com/varium-ai/bosapi/stargazers"><img src="https://img.shields.io/github/stars/varium-ai/bosapi?style=flat-square&logo=github&color=111827" alt="GitHub Stars"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-4f46e5?style=flat-square" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/backend-Go_1.26-00ADD8?style=flat-square" alt="Go 1.26">
  <img src="https://img.shields.io/badge/console-React_+_TypeScript-3178C6?style=flat-square" alt="React + TypeScript">
  <img src="https://img.shields.io/badge/deploy-Docker_Compose-2496ED?style=flat-square" alt="Docker Compose">
  <a href="https://pypi.org/project/bosapi/"><img src="https://img.shields.io/pypi/v/bosapi?style=flat-square&logo=pypi&logoColor=white&color=3775A9" alt="PyPI Package"></a>
</p>

<p align="center">
  <strong>English</strong> &nbsp;·&nbsp;
  <a href="README.zh.md"><strong>Simplified Chinese (ZH-CN)</strong></a> &nbsp;·&nbsp;
  <a href="https://bosapi.net/"><strong>Website</strong></a> &nbsp;·&nbsp;
  <a href="https://bosapi.net/docs/"><strong>Docs</strong></a>
</p>

<p align="center">
  <a href="#how-bos-api-compares">Why BOS API</a> &nbsp;·&nbsp;
  <a href="#quick-start"><strong>Quick start</strong></a> &nbsp;·&nbsp;
  <a href="#coding-agents--sdk-setup"><strong>Coding agents &amp; OAuth</strong></a> &nbsp;·&nbsp;
  <a href="#console-preview">Console preview</a> &nbsp;·&nbsp;
  <a href="#try-free-browser-tools">Free browser tools</a> &nbsp;·&nbsp;
  <a href="#contributing--license">Contribute</a>
</p>

---

## Why self-host BOS API?

Most engineering teams start by pasting raw OpenAI or Anthropic master keys into laptops, `.env` files, and AI coding assistants—until an unrevoked key leaks, a retry loop drains the monthly budget, or nobody can tell which tool consumed 80M tokens.

**BOS API** puts a lightweight Go + React control plane on your own infrastructure:

- **Vault upstream credentials on-prem** — Store provider API keys and authorized official subscription OAuth sessions inside your server instead of handing prompts to a third-party multi-tenant SaaS proxy.
- **Built for AI coding agents & multi-protocol routing** — Connect **Claude Code, Codex, Cursor, Cline, Gemini CLI**, and standard SDKs through OpenAI Chat Completions, OpenAI Responses, Anthropic Messages, and Gemini interfaces.
- **Scoped team keys & rolling quotas** — Organize access by team, restrict allowed models per key, and enforce QPS rate limits and periodic rolling budgets before runaway requests hit upstream billing.
- **In-memory secret redaction & safety observations** — Redact credential-like patterns in supported user-input fields before forwarding upstream, observe output code markers and tool authorizations, and review bounded, redacted evidence by Request ID.
- **Zero token markup & localized operations console** — Bring your own upstream accounts and model credits with 0% proxy fees, managed through a built-in MFA/RBAC console localized in **English, Simplified Chinese, Japanese, German, and Spanish**.

### How BOS API compares

| Capability | BOS API (Community OSS) | Python LLM Proxies *(e.g. LiteLLM)* | Hosted AI Gateways *(e.g. Portkey Cloud)* |
| --- | --- | --- | --- |
| **Runtime & footprint** | Compiled **Go 1.26** binary serving embedded React UI (`go` mode) + MySQL/Redis | Python / FastAPI runtime + separate Node/Prisma admin stack | Vendor-operated multi-tenant cloud |
| **Credential & prompt custody** | **100% self-hosted on-prem** — keys, OAuth sessions & prompts stay on your host | Self-hosted on-prem | Traffic traverses third-party SaaS cloud *(unless enterprise VPC tier)* |
| **Per-token proxy markup** | **0% markup** (MIT-licensed, BYO accounts) | 0% markup (self-hosted OSS) | Free quota tiers, then SaaS platform or volume fees |
| **Coding agents & official OAuth** | First-class **Claude Code, Codex, Cursor, Cline & Gemini CLI** (`Chat Completions`, `Responses`, `Anthropic Messages`, `Gemini`) + supported **official subscription OAuth flows** | Broad provider SDK routing; primarily raw API-key oriented | Virtual-key routing across hosted proxy endpoints |
| **In-memory credential redaction** | **Built-in locally (0 external API calls)** — redacts credential patterns in supported user inputs + Request ID audit observations | Requires configuring external guardrail hooks or paid enterprise add-ons | Cloud guardrail plugins / paid tier add-ons |
| **Admin security & localization** | Built-in **MFA, login lockout, RBAC, org isolation** & 5-language console (`EN/ZH/JA/DE/ES`) | Basic OSS UI *(SSO/RBAC & guardrails often enterprise-gated)* | Managed SaaS dashboard |

---

## Quick start

Run BOS API on **macOS, Linux, or Windows** with Docker (OrbStack, Docker Desktop, or Docker Engine with Compose v2). If Docker is missing or stopped, `./install.sh` and `.\install.ps1` guide installation or start it automatically.

### 1. Launch with Docker Compose

**macOS / Linux:**

```bash
git clone https://github.com/varium-ai/bosapi.git
cd bosapi
./install.sh
./deploy/stack.sh status
curl --fail --silent --show-error http://127.0.0.1:18080/health/ready
```

**Windows (PowerShell):**

```powershell
git clone https://github.com/varium-ai/bosapi.git
cd bosapi
.\install.ps1
```

The first run builds the Go backend and React administration console from source, starts MySQL 8.4 and Redis 7.4, applies database migrations, and creates the initial administrator account.

> **Deploying on a remote Linux server?** Keep the default loopback bind and open the console securely over an SSH tunnel (`ssh -L 18080:127.0.0.1:18080 user@your-server`), or put BOS API behind HTTPS using the [deployment guide](deploy/README.md) (which also includes an optional host Docker setup helper for fresh Ubuntu 26.04 machines).
>
> **No server, want to share a scoped key with friends?** Run `./deploy/stack.sh share` (or `.\install.ps1 -Share` on Windows PowerShell) to get a free temporary Cloudflare Tunnel HTTPS Base URL without opening local firewall ports (run `./deploy/stack.sh share-stop` / `.\install.ps1 -ShareStop` anytime to close it, or set `BOS_CLOUDFLARE_TUNNEL_TOKEN` in `deploy/stack.env` for a permanent custom domain).

### 2. Connect an upstream channel & issue a team key

1. Open **http://127.0.0.1:18080/login** (`deploy/stack.env` holds the generated initial administrator credentials with `0600` permissions—keep it private). MFA is optional for local startups and can be enabled in the console or enforced via `BOS_ENFORCE_ADMIN_MFA=true` in `deploy/stack.env`.
2. Add an upstream provider channel using an **API key** or a supported **official subscription (OAuth)** flow, then assign models to your organization.
3. Issue a scoped gateway API Key for your application or coding tool.

### 3. Verify with `curl`

```bash
export BOS_GATEWAY_KEY="YOUR_GATEWAY_API_KEY"

curl --fail-with-body "http://127.0.0.1:18080/v1/chat/completions" \
  -H "Authorization: Bearer $BOS_GATEWAY_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "YOUR_MODEL_ID",
    "messages": [
      {"role": "user", "content": "Say hello in one sentence."}
    ]
  }'
```

---

## Coding agents & SDK setup

Point your daily AI coding assistants and existing SDKs at your self-hosted BOS API instance without rewriting application logic. Available models and protocol conversion depend on the configured upstream channel.

### Claude Code (Anthropic Messages interface)

Claude Code connects to the gateway root (without `/v1`):

```bash
export ANTHROPIC_BASE_URL="http://127.0.0.1:18080"
export ANTHROPIC_AUTH_TOKEN="$BOS_GATEWAY_KEY"
claude
```

### Codex, Cursor & OpenAI SDKs (Responses & Chat Completions)

Standard OpenAI-compatible clients use the `/v1` base URL. For ChatGPT / Codex official OAuth channels, use the **Responses** interface for full Codex capabilities (a bounded Chat Completions bridge is also available for text, images, and function tools; see the [official subscription account guide](backend/docs/subscription-accounts.md)):

```bash
export OPENAI_BASE_URL="http://127.0.0.1:18080/v1"
export OPENAI_API_KEY="$BOS_GATEWAY_KEY"
```

---

## Console preview

### 1. Unified operations, token accounting & runtime health

Track request volume, input/output token breakdowns, recorded costs, rolling 5-minute HTTP error rates, MySQL/Redis health, and recent security observations from one workspace overview.

![BOS API operations overview with synthetic demonstration data](assets/readme/console-overview.png)

### 2. In-memory credential redaction & Request ID audit evidence

Inspect matched rule identifiers, `Request ID`s, policy outcomes, and field-level locations. Built-in checks redact credential-like patterns in memory and store bounded, masked evidence (expiring after 7 days) without persisting raw prompts or tool parameters.

![BOS API security event details drawer with redacted evidence](assets/readme/security-redaction.png)

<details>
<summary><strong>View scoped team API Keys &amp; official OAuth channel management</strong></summary>

<br>

#### Scoped team API Keys & periodic rolling quotas

Issue per-squad or per-agent gateway keys (Claude Code, Codex CLI, Cursor IDE, CI runners) with independent QPS caps, IP allowlists, and daily/monthly rolling quota circuit breakers.

![BOS API scoped team keys and rolling quotas](assets/readme/team-keys-quotas.png)

<br>

#### Upstream provider channels & official OAuth subscription pools

Manage official subscription OAuth channels (Anthropic Messages, OpenAI Responses, Gemini) alongside direct enterprise API keys with priority and concurrency controls.

![BOS API upstream OAuth and API-key channels](assets/readme/upstream-oauth-channels.png)

</details>

<p align="center"><sub>Actual BOS API Community Edition web console rendered at 2x Retina with synthetic demonstration data &nbsp;·&nbsp; <a href="https://www.youtube.com/watch?v=RXKb4b65WiE">Watch walkthrough video on YouTube →</a></sub></p>

---

## Try free browser tools

Want to test gateway commands, inspect prompt payloads, or model token budgets before spinning up Docker? These standalone utilities run **100% locally in your browser** with no account required:

| Free Browser Tool | What It Does |
| --- | --- |
| [**Prompt Injection & Secret Scanner**](https://bosapi.net/tools/prompt-security-scanner/) | Scan prompts offline in your browser for instruction overrides, bounded Base64/Hex/URL/Unicode payloads, and accidental credential leaks. |
| [**OpenAI-Compatible cURL Generator**](https://bosapi.net/tools/request-builder/) | Generate POSIX-safe `/v1/chat/completions` terminal verification commands locally without pasting live API keys. |
| [**LLM Cost & Proxy Markup Calculator**](https://bosapi.net/tools/llm-cost-calculator/) | Estimate monthly team input/output token spend and compare percentage-markup proxies against zero-markup self-hosting. |

---

## Built-in security & edition scope

### In-memory inspection controls

Built-in community inspection runs locally inside your gateway container with zero external security API calls:

| Control | Community Behavior |
| --- | --- |
| **Inbound credential redaction** | Inspects supported current-user-input fields and redacts credential-like values in memory before forwarding upstream (including in `observe` mode when upstream inspection is enabled). |
| **Output & tool checks** | Observes supported model-output code markers and checks tool content and declared tool authorization. |
| **Per-key policy toggles** | Independent upstream and downstream inspection controls per API Key; default global tool mode is `observe`. |
| **Bounded redacted evidence** | Stores at most 8 redacted evidence items per event (expiring after 7 days) and never stores raw tool parameters or results. |

### Community edition capacity

The MIT-licensed **BOS API Community Edition** is **free forever with 0% token markup**—purpose-built for individual developers, homelabs, and core engineering squads (**up to 2 isolated organizations and 10 scoped gateway API Keys per installation**, with full MFA, RBAC, supported official OAuth subscription channels, and local in-memory credential redaction included).

<details>
<summary><strong>Included capabilities, capacity semantics, and edition boundaries</strong></summary>

<br>

| Area | Included in Community Edition |
| --- | --- |
| **Administration** | MFA enforcement, login lockout, role-based access control, and organization isolation |
| **Upstream channels** | Shared provider channels, model assignments, API-key credentials, and supported official OAuth subscription flows |
| **Gateway API Keys** | Creation, import, duplication, rotation, model allowlists, periodic quotas, and QPS rate limits |
| **Observability** | Token and cost accounting, request diagnostics, runtime health checks, and local security events |
| **Deployment** | Source-built Docker Compose stack, optional HTTPS (`compose.https.yml` / Caddy / Nginx), and manual upgrades |

- **Capacity accounting:** The initial organization and disabled resources count toward capacity. Deleting an API Key releases its slot, and rotating an existing Key does not consume an extra slot. Removing an organization disables it while retaining its slot. Batch imports exceeding capacity return `HTTP 409` without deleting existing data.
- **Edition boundary:** Commercial capabilities—such as organization-private channels, configurable automatic routing rules, proprietary injection/obfuscation detectors, custom security rules and event Webhooks, scheduled usage report jobs, online image updaters, and blue/green HA controllers—are not part of this community source tree. Full technical details are documented in [`COMMUNITY_SCOPE.md`](COMMUNITY_SCOPE.md).

</details>

---

## Configuration & operations

Run `./deploy/stack.sh init` before startup if you want to customize [`deploy/stack.env.example`](deploy/stack.env.example) ahead of first boot. Preserve your generated database passwords, JWT signing secret, and encryption key across upgrades.

<details>
<summary><strong>Common environment variables, OAuth client setup &amp; telemetry opt-out</strong></summary>

<br>

| Variable | Purpose |
| --- | --- |
| `BOSAPI_PORT` | Loopback HTTP port (default: `18080`) |
| `BOS_PRIMARY_DOMAIN` | Public HTTPS gateway origin when running behind a reverse proxy |
| `BOS_WEB_DELIVERY` | Frontend serving mode: `go` (default single binary delivery) or `nginx` |
| `BOS_ALLOWED_UPSTREAM_HOSTS` | Explicit allowlist exceptions for trusted private upstream model hosts |
| `BOS_ENFORCE_ADMIN_MFA` | Enforces administrator MFA enrollment (enabled by default) |
| `BOS_USAGE_REPORTING_FORCE_DISABLED` | Set to `true` to completely disable installation heartbeat telemetry |

- **Google / Antigravity OAuth clients:** Using Gemini CLI / Code Assist or Antigravity subscription OAuth sign-in requires configuring your own authorized OAuth client credentials (`BOS_GEMINI_OAUTH_CLIENT_ID` + `BOS_GEMINI_OAUTH_CLIENT_SECRET`, or `BOS_ANTIGRAVITY_OAUTH_CLIENT_ID` + `BOS_ANTIGRAVITY_OAUTH_CLIENT_SECRET`).
- **Transparent installation telemetry:** Anonymous installation heartbeats (random deployment UUID, build version, OS/arch) are enabled on first startup if no preference is saved, and never include prompts, business logs, or credentials. You can opt out permanently in **Settings** or set `BOS_USAGE_REPORTING_FORCE_DISABLED=true` before first startup (payload schema: [`usage_reporting.json`](backend/internal/gateway/application/usage_reporting.json)).
- **Optional GeoIP:** No GeoLite2 database is bundled; mount your own licensed `.mmdb.gz` and set `BOS_GEOIP_DB` if IP location enrichment is desired.
- **Upgrades & backups:** Back up MySQL, encrypted gateway data, and `deploy/stack.env` before running `./deploy/stack.sh up --source` on a reviewed version. `./deploy/stack.sh down` stops containers while preserving named data volumes. The community database schema targets fresh installations and is separate from commercial deployment schemas.

</details>

---

## Documentation

| Resource | Link |
| --- | --- |
| **Official website & guides** | [bosapi.net](https://bosapi.net/) · [Documentation hub](https://bosapi.net/docs/) |
| **Architecture & use-case guides** | [Coding Agent Gateway](https://bosapi.net/use-cases/coding-agents/) · [Enterprise AI Security](https://bosapi.net/solutions/enterprise-ai-security/) · [Two-Way LLM Guardrails](https://bosapi.net/features/llm-guardrails/) |
| **Official subscription OAuth** | [Subscription account guide](backend/docs/subscription-accounts.md) · [Online OAuth docs](https://bosapi.net/docs/subscription-accounts/) |
| **Community scope & limits** | [`COMMUNITY_SCOPE.md`](COMMUNITY_SCOPE.md) |
| **Deployment & environment** | [`deploy/README.md`](deploy/README.md) · [`deploy/stack.env.example`](deploy/stack.env.example) |
| **Source development** | [Go backend](backend/README.md) · [React console](frontend/README.md) |
| **Security & licensing** | [`SECURITY.md`](SECURITY.md) · [`LICENSING.md`](LICENSING.md) · [`THIRD_PARTY_NOTICES.txt`](THIRD_PARTY_NOTICES.txt) |

---

## Development & verification

The backend targets **Go 1.26** and the web console targets **Node.js 22** with **pnpm 9.15.9**.

<details>
<summary><strong>Local build and repository hygiene checks</strong></summary>

<br>

```bash
cd frontend
pnpm install --frozen-lockfile
pnpm run check
pnpm run build

cd ../backend
go test -race ./...
go vet ./...
go build ./...

cd ..
node tools/check_repository_language.cjs
python3 tools/check_community_source.py
```

</details>

## Contributing & license

Contributions, bug reports, and documentation improvements are welcome—please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before opening a pull request, and report security vulnerabilities privately via [`SECURITY.md`](SECURITY.md).

BOS API's original source code is released under the [MIT License](LICENSE). Third-party dependencies and product marks remain subject to their respective licenses; see [`LICENSING.md`](LICENSING.md) and [`THIRD_PARTY_NOTICES.txt`](THIRD_PARTY_NOTICES.txt).

---

## Community & acknowledgements

- **[LINUX DO](https://linux.do/)** — Official community partner and open-source developer forum. Thank you to the LINUX DO community for feedback, testing, and support.

---

## Support & star history

If **BOS API** helps you keep raw master API keys off developer laptops, route Claude Code or Codex across a squad, or audit LLM token spend on your own server, please consider giving this repository a **Star** on GitHub—it directly helps more engineering teams discover self-hosted AI security.

<p align="center">
  <a href="https://star-history.com/#varium-ai/bosapi&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=varium-ai/bosapi&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=varium-ai/bosapi&type=Date" />
      <img alt="BOS API GitHub Star History" src="https://api.star-history.com/svg?repos=varium-ai/bosapi&type=Date" width="680" />
    </picture>
  </a>
</p>

<p align="center">
  <a href="https://bosapi.net/"><strong>BOS API</strong></a><br>
  <sub>Your models. One gateway. Self-hosted on your infrastructure.</sub>
</p>
