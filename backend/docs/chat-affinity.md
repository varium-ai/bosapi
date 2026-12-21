# Upstream conversation affinity

All model names are supported. Authenticated conversation requests attach stable
`session_id` and `X-Session-ID` routing hints for API key and subscription
providers. Supported entry points are OpenAI Chat Completions and Responses,
Anthropic Messages (including Claude Code), Gemini generateContent and
streamGenerateContent, and the Responses WebSocket handshake. HTTP streaming
uses the same mechanism. Model listing, token counting, embeddings, and provider
probes do not receive conversation identifiers.

Identity is captured before model rewriting, protocol conversion, and
subscription request wrapping. Session sources are tried in this order:

1. Headers: `session_id`, `conversation_id`, `X-BOS-Conversation-ID`,
   `X-Claude-Code-Session-Id`, `Session-Id`, `X-Session-Id`, `Conversation-Id`,
   `X-OpenCode-Session`, `X-Session-Affinity`, `X-Conversation-ID`.
2. `metadata.bos_conversation_id` or `metadata.session_id`.
3. The session component of Claude Code's legacy or JSON `metadata.user_id`.
4. `prompt_cache_key`.
5. A digest of the prefix through the first user turn, including system
   instructions (`messages`, Responses `input`, or Gemini `contents`).

Explicit values are trimmed, limited to 512 bytes, and rejected as sources when
they contain control characters. Generated UUIDs are scoped to the selected
provider, organization, and API key ID. Raw identifiers and message text are
not exposed in these headers. Existing native Codex session headers and
turn-state mapping are preserved, as are Claude's native identity metadata.
No arbitrary client headers or Codex turn state are copied to other accounts.
Claude requests also synchronize `X-Claude-Code-Session-Id` with the session
component of the final `metadata.user_id`, including OAuth masking. When no
native session is present, this header uses the generated UUID.

Antigravity OAuth generation requests targeting Claude models additionally carry
a scoped, stable negative decimal string in the inner `request.sessionId` field. This private
extension is not added to Gemini model requests, public Gemini API key requests,
or Gemini Code Assist requests.
Existing native metadata is preserved. Other protocols receive no new body
fields.

Clients should provide a unique, stable session identifier per conversation.
Without one, independent conversations with identical initial instructions and
first user messages share a derived identifier within the same scope. Trimming
history or changing the initial prefix can change the fallback identifier.
Provider failover changes generated UUIDs. A WebSocket handshake requires an
explicit header source because conversation messages arrive after the handshake.

These headers require upstream router support to provide worker affinity.
They do not themselves guarantee routing or cache hits. Session affinity does not store conversation history; clients must
continue supplying the context required by their protocol. Thinking controls
and token limits remain subject to normal forwarding and upstream behavior.

## Comparison with sub2api

Reviewed the Wei-Shaw/sub2api main source on 2026-12-18. The Git reference fetched
for this review was `e1f344e18251c1632bb4805570a6ace8e8dd9499`.
Relevant upstream source locations:

- `backend/internal/service/openai_gateway_chat_session_id.go`: optional
  `openai_chat_session_id` account setting supplies an isolated `X-Session-ID`
  for OpenAI API key Chat Completions, aimed at self-hosted routers.
- `backend/internal/service/openai_gateway_chat_completions.go`: converted
  Responses requests derive `session_id` from `prompt_cache_key`.
- `backend/internal/service/openai_gateway_scheduling.go` and
  `openai_opencode_session.go`: recognize several client session headers and
  preserve source hints before conversion.
- `backend/internal/service/gateway_upstream_request.go`: synchronize Claude's
  header with the final session in `metadata.user_id`.
- `backend/internal/pkg/antigravity/request_transformer.go`: Antigravity inner
  `sessionId` derives from the first user text, overridden by available Claude
  metadata. Its Gemini model conversion path does not add this field; the
  protocol-specific restriction is retained here.

This gateway follows the protocol-specific field placement, while deliberately
using provider/organization/key-scoped SHA-256 identifiers and enabling generic
routing hints for all conversation providers without an account opt-in. Its
message-prefix fallback includes system instructions and the first user turn.
It retains existing Codex behavior rather than adopting sub2api's additional
optional device/session fingerprint convergence policies. Generic hints cannot
prove an upstream routes by session or retains conversation state.
