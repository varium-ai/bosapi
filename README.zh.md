<p align="center">
  <a href="https://bosapi.net/zh/" title="BOS API — 开源自托管企业 AI 安全网关">
    <img src="assets/readme/banner.png" width="1200" alt="BosAPI — 自托管企业 AI 安全网关。将上游 API Key 与官方 OAuth 订阅留在自有服务器，签发带配额的团队密钥，内存级凭证脱敏并审计 Token 用量。">
  </a>
</p>

<h3 align="center">面向研发团队与 AI 编程助手的开源、自托管 AI 安全网关。</h3>

<p align="center">
  将上游模型厂商主 API Key 与官方 OAuth 订阅统一托管在自有服务器内。<br>
  按团队签发精细化配额子密钥，在内存中实时脱敏误粘的敏感凭证，并以 <strong>0% Token 抽成</strong> 审计真实调用成本。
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
  <a href="README.md"><strong>English</strong></a> &nbsp;·&nbsp;
  <strong>简体中文</strong> &nbsp;·&nbsp;
  <a href="https://bosapi.net/zh/"><strong>官方网站</strong></a> &nbsp;·&nbsp;
  <a href="https://bosapi.net/zh/docs/"><strong>在线文档</strong></a>
</p>

<p align="center">
  <a href="#架构对比与选型定位">方案对比</a> &nbsp;·&nbsp;
  <a href="#快速开始"><strong>快速开始</strong></a> &nbsp;·&nbsp;
  <a href="#ai-编程助手与-sdk-接入"><strong>Claude Code / Codex 接入</strong></a> &nbsp;·&nbsp;
  <a href="#控制台实机预览">控制台预览</a> &nbsp;·&nbsp;
  <a href="#免登录在线开发者工具">免费在线工具</a> &nbsp;·&nbsp;
  <a href="#贡献指南与开源协议">参与贡献</a>
</p>

---

## 为什么选择自托管 BOS API？

多数工程团队在引入大模型时，都是直接把 OpenAI 或 Anthropic 的原始主 API Key 复制进个人笔记本、`.env` 文件与各类 AI 编程插件中——直到某把未吊销的密钥泄露、某次死循环重试在几小时内打穿月度预算，或者月底收到巨额账单却根本查不出是哪款工具消耗了 8,000 万 Token。

**BOS API** 将一套轻量的 **Go + React** 控制平面直接部署在你自己的基础设施之上：

- **上游主密钥与官方 OAuth 订阅不出内网** — 将模型厂商 API Key 与已获授权的官方订阅（OAuth）会话安全保存在自有服务器中，无需将业务提示词交给第三方多租户 SaaS 代理中转。
- **专为 AI 编程助手与多协议路由打造** — 通过 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 与 Gemini 标准接口，开箱直连 **Claude Code、Codex、Cursor、Cline、Gemini CLI** 及各类主流 SDK。
- **团队级子密钥与滚动配额管控** — 按组织划分模型访问白名单，为每把网关 API Key 独立配置 QPS 速率上限与周期性滚动预算，在失控请求打到上游账单前及时熔断。
- **内存级凭证脱敏与安全观测** — 请求转发上游前，在容器内存中自动脱敏受支持用户输入字段里的疑似密钥与凭证，观测模型输出代码标记及工具授权状态，并按 `Request ID` 留存有界脱敏审计证据。
- **0% Token 过路抽成与原生 5 语控制台** — 自带上游账号与算力额度，BOS API 绝不倒卖 Token 或抽取百分比过路费；内置支持 **简体中文、英语、日语、德语、西班牙语** 的 MFA / RBAC 可视化运维控制台。

### 架构对比与选型定位

| 核心维度 | BOS API（Community 开源版） | Python 类大模型代理 *(如 LiteLLM)* | 云端托管 SaaS 网关 *(如 Portkey Cloud)* |
| --- | --- | --- | --- |
| **运行时与资源开销** | 编译型 **Go 1.26** 单二进制内嵌 React 控制台（`go` 模式）+ MySQL/Redis | Python / FastAPI 运行时 + 独立 Node/Prisma 管理端依赖 | 厂商托管的多租户公有云服务 |
| **主密钥与提示词归属** | **100% 私有自托管** — 上游 Key、OAuth 会话与提示词留在自有主机 | 私有自托管 | 流量需经过第三方 SaaS 云端中转 *(除非采购企业专有云)* |
| **Token 代理抽成** | **0% 抽成**（MIT 开源协议，自备上游账号） | 0% 抽成（开源自托管） | 超出免费额度后按请求量或 SaaS 订阅阶梯计费 |
| **AI 编程助手与官方 OAuth** | 原生适配 **Claude Code、Codex、Cursor、Cline、Gemini CLI**（`Chat Completions` / `Responses` / `Anthropic Messages` / `Gemini`）并支持 **官方订阅 OAuth 渠道** | 侧重通用 SDK 路由，主要围绕传统 API Key 模式 | 基于云端代理端点的虚拟 Key 转发 |
| **内置内存级凭证脱敏** | **容器本地内置（0 外部安全 API 调用）** — 自动脱敏受支持输入中的疑似密钥并关联 `Request ID` 审计记录 | 需额外挂载外部护栏钩子或采购企业版插件 | 依赖云端护栏插件或高阶付费套餐 |
| **后台安全与多语言支持** | 内置 **强制 MFA、登录防爆破锁定、RBAC、组织隔离** 及中/英/日/德/西 5 语控制台 | 基础开源面板 *(SSO / RBAC 与护栏能力多属企业版)* | 托管式 SaaS 控制台 |

---

## 快速开始

支持在 **macOS、Linux 或 Windows** 主机上一键启动（需 Docker，如 OrbStack、Docker Desktop 或 Docker Engine + Compose v2）。如果本机尚未安装或未启动 Docker，`./install.sh` 与 `.\install.ps1` 会自动检测并引导安装或拉起。

### 1. 使用 Docker Compose 启动服务

**macOS / Linux：**

```bash
git clone https://github.com/varium-ai/bosapi.git
cd bosapi
./install.sh
./deploy/stack.sh status
curl --fail --silent --show-error http://127.0.0.1:18080/health/ready
```

**Windows（PowerShell）：**

```powershell
git clone https://github.com/varium-ai/bosapi.git
cd bosapi
.\install.ps1
```

首次运行将从源码编译 Go 后端与 React 管理控制台，启动 MySQL 8.4 与 Redis 7.4，自动执行数据库迁移并生成初始超级管理员账号。

> **在远程 Linux 服务器上部署？** 建议保持默认的本地回环绑定（Loopback），通过 SSH 隧道安全访问控制台（`ssh -L 18080:127.0.0.1:18080 user@your-server`），或参照 [部署指南 (`deploy/README.md`)](deploy/README.md) 配置 HTTPS 反向代理（内附全新 Ubuntu 26.04 主机的 Docker 环境初始化辅助脚本）。
>
> **没有云服务器，但想把限额子 Key 分享给朋友？** 直接运行 `./deploy/stack.sh share`（Windows PowerShell 运行 `.\install.ps1 -Share`），无需安装任何客户端或开放本地端口，几秒钟即可通过 Cloudflare Quick Tunnel 生成免费公网 HTTPS Base URL（随时可用 `./deploy/stack.sh share-stop` 或 `.\install.ps1 -ShareStop` 关闭；若想绑定自有固定域名，在 `deploy/stack.env` 中配置 `BOS_CLOUDFLARE_TUNNEL_TOKEN` 即可）。

### 2. 接入上游渠道并签发团队 API Key

1. 打开 **http://127.0.0.1:18080/login**（生成的初始管理员凭据保存在权限为 `0600` 的 `deploy/stack.env` 中，请妥善保管）。本地首次启动默认不强制 2FA，如需公网暴露可在后台手动开启，或在 `deploy/stack.env` 中设置 `BOS_ENFORCE_ADMIN_MFA=true`。
2. 使用 **上游 API Key** 或受支持的 **官方订阅（OAuth）授权流程** 添加上游渠道，并将模型分配给对应组织。
3. 为业务应用或研发成员的 AI 编程工具签发限定权限范围的网关 API Key。

### 3. 使用 `curl` 验证连通性

```bash
export BOS_GATEWAY_KEY="YOUR_GATEWAY_API_KEY"

curl --fail-with-body "http://127.0.0.1:18080/v1/chat/completions" \
  -H "Authorization: Bearer $BOS_GATEWAY_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "YOUR_MODEL_ID",
    "messages": [
      {"role": "user", "content": "请用一句话打个招呼。"}
    ]
  }'
```

---

## AI 编程助手与 SDK 接入

无需改动任何业务代码，即可将团队日常使用的 AI 编程终端与标准 SDK 指向自托管的 BOS API 实例。具体可用模型与协议转换能力取决于所配置的上游渠道。

### Claude Code（Anthropic Messages 协议接口）

Claude Code 直接连接网关根地址（不带 `/v1` 后缀）：

```bash
export ANTHROPIC_BASE_URL="http://127.0.0.1:18080"
export ANTHROPIC_AUTH_TOKEN="$BOS_GATEWAY_KEY"
claude
```

### Codex、Cursor 与 OpenAI 兼容 SDK（Responses & Chat Completions）

标准 OpenAI 兼容客户端使用带 `/v1` 的基础地址。对于 ChatGPT / Codex 官方 OAuth 订阅渠道，推荐使用 **Responses** 接口以获得完整 Codex 能力（同时提供面向文本、图像与函数工具调用的有界 Chat Completions 桥接；详见 [官方订阅账号配置指南](backend/docs/subscription-accounts.md)）：

```bash
export OPENAI_BASE_URL="http://127.0.0.1:18080/v1"
export OPENAI_API_KEY="$BOS_GATEWAY_KEY"
```

---

## 控制台实机预览

### 1. 统一运行概览、Token 费用核算与基础设施健康度

在单一工作区视图内实时掌握全平台调用总量、输入/输出 Token 明细、累计核算成本、5 分钟滑动窗口 HTTP 错误率、MySQL / Redis / 队列运行状态以及近期安全观测记录。

![BOS API 简体中文运行概览大盘（合成演示数据）](assets/readme/console-overview.zh.png)

### 2. 内存级凭证脱敏与 Request ID 脱敏证据溯源

按关联 `Request ID` 展开安全事件详情抽屉，直观核查命中的内置风控规则、字段内精确行列位置与已脱敏上下文片段（如 `[凭证已隐藏]`）。单条事件最多留存 8 条脱敏证据且 7 天自动过期清理，绝不落盘原始提示词或工具参数。

![BOS API 安全事件详情抽屉与内存脱敏证据（合成演示数据）](assets/readme/security-redaction.zh.png)

<details>
<summary><strong>展开查看：团队受限 API 密钥滚动配额 &amp; 官方订阅 OAuth 上游渠道管理</strong></summary>

<br>

#### 团队受限 API 密钥与周期滚动配额熔断

按组织与工程角色为 Claude Code、Codex CLI、Cursor IDE、CI 评测流水线签发独立网关子密钥，实时追踪近 30 天消费与日/月滚动额度进度，支持一键导入主流客户端。

![BOS API 团队受限密钥与滚动配额进度（合成演示数据）](assets/readme/team-keys-quotas.zh.png)

<br>

#### 上游模型渠道与官方订阅（OAuth）托管池

统一托管 Anthropic Messages、OpenAI Responses、Gemini 官方订阅 `oauth` 渠道与直连企业 `apikey` 渠道，支持优先级与并发上限精细调度。

![BOS API 上游官方 OAuth 与 API Key 渠道管理（合成演示数据）](assets/readme/upstream-oauth-channels.zh.png)

</details>

<p align="center"><sub>基于 BOS API Community 社区版真实前端 2x Retina 无损截取（合成演示数据） &nbsp;·&nbsp; <a href="https://www.youtube.com/watch?v=RXKb4b65WiE">观看完整演示视频 →</a></sub></p>

---

## 免登录在线开发者工具

想在启动 Docker 前快速生成网关调试命令、排查提示词泄露风险或测算团队月度 Token 账单？以下独立开发者工具 **100% 在本地浏览器内离线运行**，无需注册登录：

| 免费纯前端工具 | 核心用途 |
| --- | --- |
| [**提示词注入与密钥泄露离线扫描器**](https://bosapi.net/zh/tools/prompt-security-scanner/) | 在浏览器本地离线检测提示词中的越狱指令覆盖、有界 Base64/Hex/URL/Unicode 编码载荷以及误粘贴的 API 密钥。 |
| [**OpenAI / Anthropic 兼容 cURL 生成器**](https://bosapi.net/zh/tools/request-builder/) | 无需粘贴真实线上私钥，在本地生成符合 POSIX 转义规范的终端联调验证命令。 |
| [**大模型 Token 成本与网关抽成计算器**](https://bosapi.net/zh/tools/llm-cost-calculator/) | 估算研发团队每月的输入/输出 Token 开销，直观对比按比例抽成的第三方代理与 0% 抽成私有自托管的年度成本差异。 |

---

## 内置安全机制与开源版能力边界

### 内存级安全检查控制

社区版内置安全检查完全在本地网关容器内运行，不依赖任何外部第三方安全 API：

| 安全控制项 | Community 社区版行为 |
| --- | --- |
| **入站凭证实时脱敏** | 检查受支持的当前用户输入字段，在转发上游前于内存中自动脱敏疑似密钥与凭据值（开启上游检查时，在 `observe` 观测模式下同样生效）。 |
| **输出与工具调用检查** | 观测受支持的模型输出代码标记，并核验工具内容与已声明的工具授权范围。 |
| **单 Key 独立策略开关** | 每把网关 API Key 均支持独立控制上下游检查开关；全局工具模式默认为 `observe`（观测）。 |
| **有界脱敏证据留存** | 单条事件最多保留 8 项脱敏后的证据片段（7 天自动过期），绝不落盘保存原始工具参数或返回结果。 |

### Community 社区版容量与定位

本开源仓库构建基于 MIT 协议发布的 **BOS API Community 社区版**，**永久免费且 0% Token 抽成**——专为独立开发者、Homelab 玩家与核心工程小队设计（**单实例支持最多 2 个隔离组织与 10 把受控网关 API Key**，完整包含管理员 MFA、RBAC、受支持的官方 OAuth 订阅渠道及本地内存级凭证脱敏）。

<details>
<summary><strong>查看包含能力清单、容量计数规则与版本边界说明</strong></summary>

<br>

| 模块领域 | Community 社区版包含能力 |
| --- | --- |
| **安全认证与管理** | 强制管理员 MFA、登录失败锁定、基于角色的访问控制（RBAC）与组织级资源隔离 |
| **上游模型渠道** | 共享厂商渠道、模型分配管理、API Key 凭据托管及受支持的官方 OAuth 订阅接入 |
| **网关 API Keys** | 密钥创建、批量导入、复制、无感轮换、模型白名单、周期滚动配额与 QPS 速率限制 |
| **可观测性与审计** | Token 与费用统计、请求级诊断、运行时健康检查及本地安全观测事件 |
| **部署与运维** | 源码构建的 Docker Compose 技术栈、可选 HTTPS（`compose.https.yml` / Caddy / Nginx）及手动版本升级 |

- **容量计数语义**：初始默认组织以及已禁用的组织/密钥均计入容量名额。删除 API Key 会立即释放其名额；轮换现有 API Key 不会额外占用名额；移除组织会将其置为禁用状态并保留其名额槽位。超出容量上限的批量导入请求会安全返回 `HTTP 409`，不会覆盖或删除已有数据。
- **版本边界说明**：面向中大型企业的商业版专属特性——包括组织私有专属渠道、可配置自动路由规则、专有注入/混淆检测引擎、自定义安全规则与事件 Webhook 推送、定时用量报表任务、在线镜像更新器以及蓝绿高可用控制器——不包含在本社区开源代码树中。完整技术边界请查阅 [`COMMUNITY_SCOPE.md`](COMMUNITY_SCOPE.md)。

</details>

---

## 常用配置与运维

如需在首次启动前自定义环境变量（参见模板 [`deploy/stack.env.example`](deploy/stack.env.example)），请先运行 `./deploy/stack.sh init`。在跨版本升级时，请务必妥善保留已生成的数据库密码、JWT 签名密钥与数据加密主密钥。

<details>
<summary><strong>展开查看常用环境变量、OAuth 客户端配置与遥测关闭方式</strong></summary>

<br>

| 环境变量 | 作用说明 |
| --- | --- |
| `BOSAPI_PORT` | 本地回环监听 HTTP 端口（默认：`18080`） |
| `BOS_PRIMARY_DOMAIN` | 部署在反向代理后端时的公网 HTTPS 网关主域名 |
| `BOS_WEB_DELIVERY` | 前端静态资源托管模式：`go`（默认单二进制内嵌交付）或 `nginx` |
| `BOS_ALLOWED_UPSTREAM_HOSTS` | 受信任的私有内网上游模型主机显式白名单例外配置 |
| `BOS_ENFORCE_ADMIN_MFA` | 是否强制要求管理员绑定 MFA 多因素认证（默认开启） |
| `BOS_USAGE_REPORTING_FORCE_DISABLED` | 设为 `true` 可在部署层面彻底禁用匿名安装心跳遥测 |

- **Google / Antigravity OAuth 客户端**：如需使用 Gemini CLI / Code Assist 或 Antigravity 订阅 OAuth 登录，需配置你自行申请的授权 OAuth 客户端凭据（`BOS_GEMINI_OAUTH_CLIENT_ID` + `BOS_GEMINI_OAUTH_CLIENT_SECRET`，或 `BOS_ANTIGRAVITY_OAUTH_CLIENT_ID` + `BOS_ANTIGRAVITY_OAUTH_CLIENT_SECRET`）。
- **透明的匿名安装遥测**：在未保存历史偏好时，首次启动默认开启仅限安装维度的匿名心跳（随机部署 UUID、构建版本号、操作系统与 CPU 架构），**绝不包含任何提示词、业务日志或密钥凭据**。你随时可在控制台 **设置（Settings）** 中永久关闭，或在首次启动前设置 `BOS_USAGE_REPORTING_FORCE_DISABLED=true`（上报载荷结构公开于 [`usage_reporting.json`](backend/internal/gateway/application/usage_reporting.json)）。
- **可选 GeoIP 归属地解析**：仓库未捆绑 GeoLite2 数据库；如需启用 IP 地理位置解析，请自行挂载已获授权的 `.mmdb.gz` 文件并配置 `BOS_GEOIP_DB`。
- **升级与备份**：在已审阅的新版本上执行 `./deploy/stack.sh up --source` 前，请先备份 MySQL 数据库、加密网关数据卷与 `deploy/stack.env`。执行 `./deploy/stack.sh down` 会停止容器并保留命名数据卷。社区版数据库表结构面向全新安装环境，与商业版部署架构相互独立。

</details>

---

## 文档索引

| 资源分类 | 访问链接 |
| --- | --- |
| **官方网站与使用文档** | [bosapi.net/zh](https://bosapi.net/zh/) · [中文文档中心](https://bosapi.net/zh/docs/) |
| **架构与场景实践指南** | [AI 编程助手网关](https://bosapi.net/zh/use-cases/coding-agents/) · [企业 AI 安全治理](https://bosapi.net/zh/solutions/enterprise-ai-security/) · [双向大模型安全护栏](https://bosapi.net/zh/features/llm-guardrails/) |
| **官方订阅 OAuth 接入** | [仓库订阅账号指南](backend/docs/subscription-accounts.md) · [在线 OAuth 配置文档](https://bosapi.net/zh/docs/subscription-accounts/) |
| **开源版能力边界** | [`COMMUNITY_SCOPE.md`](COMMUNITY_SCOPE.md) |
| **部署与环境变量模板** | [`deploy/README.md`](deploy/README.md) · [`deploy/stack.env.example`](deploy/stack.env.example) |
| **源码二次开发指南** | [Go 后端说明 (`backend/README.md`)](backend/README.md) · [React 控制台说明 (`frontend/README.md`)](frontend/README.md) |
| **安全披露与许可声明** | [`SECURITY.md`](SECURITY.md) · [`LICENSING.md`](LICENSING.md) · [`THIRD_PARTY_NOTICES.txt`](THIRD_PARTY_NOTICES.txt) |

---

## 本地开发与构建校验

后端面向 **Go 1.26**，Web 管理控制台面向 **Node.js 22** 与 **pnpm 9.15.9**。

<details>
<summary><strong>展开查看本地编译测试与仓库门禁检查命令</strong></summary>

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

## 贡献指南与开源协议

欢迎提交代码贡献、Bug 反馈与文档改进——在发起 Pull Request 前请先阅读 [`CONTRIBUTING.md`](CONTRIBUTING.md)；如发现潜在安全漏洞，请按 [`SECURITY.md`](SECURITY.md) 指引通过私密渠道披露。

BOS API 原创源码基于 [MIT License](LICENSE) 开源发布。第三方依赖库与相关产品商标各自遵循其原始许可条款；详见 [`LICENSING.md`](LICENSING.md) 与 [`THIRD_PARTY_NOTICES.txt`](THIRD_PARTY_NOTICES.txt)。

---

## 社区交流与致谢

- **[LINUX DO](https://linux.do/)** — 感谢 LINUX DO 社区及各位佬友的交流、反馈与支持！

---

## 支持项目与 Star 趋势

如果 **BOS API** 帮你的团队避免了在个人开发机上裸奔主 API Key、顺畅管理了 Claude Code / Codex 团队配额，或让你在自有服务器上看清了真实的大模型 Token 账单，欢迎在右上角为本仓库点亮一颗 **Star**——这能让更多工程团队看到开源自托管 AI 安全网关。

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
  <a href="https://bosapi.net/zh/"><strong>BOS API</strong></a><br>
  <sub>你的模型 · 统一网关 · 私有自托管于自有基础设施</sub>
</p>
