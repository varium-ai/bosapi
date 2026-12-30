# Gateway Infrastructure

This package contains concrete adapters for persistence, upstream providers, Redis, workers, and notification transports.

Chat -> Anthropic preserves native `thinking` / `output_config` settings and
converts signed and redacted response blocks into `reasoning_content` plus the
`anthropic_thinking` history extension. See the [gateway protocol guide](../interfaces/README.md)
for the JSON/SSE client contract and tool-continuation requirements. History
restoration accepts only thinking blocks and retains normal tool validation.
Model capability `anthropic_thinking_budget_tokens` may override effort to
standard thinking budgets. The valid effort is preserved in
`output_config.effort`; unknown hints use `high`. Zero disables one effort,
positive budgets use a minimum of 1024, and an omitted effort falls back to
adaptive thinking. A budget that meets or exceeds the caller's output limit is
capped below that limit without changing it.

Messages requests routed to an OpenAI Chat provider support `output_config.format`
with `type: "json_schema"` and an object-valued `schema`. The adapter preserves the
schema and sends it as `response_format.json_schema` with `name: "response"` and
`strict: true`. A null format is treated as absent. Schema support is determined by
the upstream; unsupported schemas return an upstream error without retrying as
unconstrained text. This applies to both JSON and streaming responses. Other
cross-protocol targets retain their existing feature boundaries.
