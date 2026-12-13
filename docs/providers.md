# Providers — verified limits and the cost model

Researched from official docs. Anything not confirmable is marked **UNVERIFIED**.
Re-measure before trusting: see `cmd/spike` and the P0 gate.

## LLM providers

| Provider | Model | RPM | RPD | TPM | TPD | Key | Notes |
|---|---|---|---|---|---|---|---|
| Groq | `qwen/qwen3.8-27b` | 30 | 1K | 8K | 200K | yes | published free tier |
| Groq | `openai/gpt-oss-120b` / `20b` | 30 | 1K | 8K | 200K | yes | published free tier |
| Groq | `llama-3.1-8b-instant`, `llama-3.3-70b-versatile` | — | — | — | — | yes | **now Enterprise / contact sales**, absent from rate table |
| Cerebras | `gpt-oss-120b` (free trial) | 5 | — | 30K uncached / 90K total | 1M TPH | yes | **$5 trial, 30 days only** |
| Cerebras | `qwen-3.8-27b` (free trial) | 300 | — | 150K uncached / 750K total | no daily cap | yes | trial only |
| OpenRouter | any `:free` variant | 20 | 50 (<10 credits) / 1000 (≥10 credits) | — | — | yes | no published TPM |
| Gemini | Flash-class (e.g. `gemini-3.8-flash`), Lite | **UNVERIFIED** | **UNVERIFIED** | **UNVERIFIED** | **UNVERIFIED** | yes, no card needed | limits only visible per-project in AI Studio |
| Mistral | — | n/a | n/a | n/a | n/a | — | free tier includes **no API usage**; API returns 402/2314 |
| Ollama | local `qwen3:4b`, `qwen2.5:1.5b` | ∞ | ∞ | ∞ | ∞ | no | M2 16 GB — free floor |

**Sources:** console.groq.com/docs/rate-limits · inference-docs.cerebras.ai/support/rate-limits · openrouter.ai/docs/api_reference/limits · ai.google.dev/gemini-api/docs/rate-limits · docs.mistral.ai/admin/billing-usage/usage-limits

### Consequences

- **Groq cannot be the backbone.** 200K tokens/day of chat is roughly two hours of a 25-agent sim.
- **Cerebras is not free** beyond a 30-day trial. Treat as a burst trial, not a tier.
- **Gemini is the only candidate for volume**, and its limits are unpublished — hence the P0 spike. Its OpenAI-compatible base URL is `https://generativelanguage.googleapis.com/v1beta/openai/`.
- **OpenRouter `:free` is a trickle** (50 RPD without a purchase). Discovery/experimentation only.
- **Mistral is out.** No free API usage.

### Router geometry

```
stakes high (post / reply / quote)  ──▶ cloud tier
                                        gemini-flash → groq → openrouter:free
stakes low (skip / like / follow / reflect) ──▶ local tier  (ollama)
any cloud failure / budget exhaustion ──▶ local tier, sim slows, keeps running
```

## Cost model

Per turn input ≈ persona (~150 tok) + 10 memories (~200) + digest (~600) + action schema (~150) ≈ **1.1k input tokens**.

| Configuration | Calls/hour | Input tok/hour | Input tok/day | Fits free tier? |
|---|---|---|---|---|
| 25 agents × 4 turns/h | 100 | 110K | 2.6M | no — needs Gemini, unverified |
| 12 agents × 3 turns/h | 36 | 40K | 950K | plausible on Gemini; local tier cuts it further |
| 12 agents, low-stakes local | ~36 | ~15K cloud | ~360K | yes, comfortably |

Reference point: OASIS measured **~335K input tokens for one step of 100 agents** (≈3.3k/agent/step). Confirm we stay an order of magnitude below that.

## Image generation

| Option | Key | Free allowance | Latency | Verdict |
|---|---|---|---|---|
| local **mflux** (MLX) — Z-Image 6B, FLUX.2-klein 4B | no | unlimited | ~20–40 s @1024² (UNVERIFIED on M2) | **tier 1** |
| **Cloudflare Workers AI** `flux-1-schnell` | yes | **10,000 neurons/day** (~hundreds of 1024² images) | ~1–5 s | **tier 2** |
| Together `juggernaut-lightning-flux` | yes | none, paid | ~2–6 s | **tier 3**, $0.0017/img |
| curated embedded library | no | — | instant | **tier 4**, always available |
| Pollinations | **yes** (was keyless) | none documented | — | **dropped** — keyless returns only cached URLs |
| HuggingFace Inference | yes | no credits for free users | — | dropped |
| Fireworks | yes | prepaid only | — | dropped |

Cloudflare endpoint: `POST https://api.cloudflare.com/client/v4/accounts/{acct}/ai/run/@cf/black-forest-labs/flux-1-schnell` (not OpenAI-shaped).
Licenses: FLUX.1 schnell/dev Apache-2.0 · SDXL OpenRAIL++-M · per-model for others **UNVERIFIED**.

## Transport and interfaces

- **MCP**: official `github.com/modelcontextprotocol/go-sdk` (v1.9.1 in use). stdio + streamable HTTP. Typed `mcp.AddTool`.
- **Digest vs JSON**: ~600 tok vs 4–6K tok for 20 posts. The digest is the primary read surface; MCP `get_timeline` returns the digest, never raw JSON.
- **A2A**: out of scope — agent↔agent task delegation, not agent↔data.

## Measured — `vopinion spike` (2026-12-13)

Live results from the P0 spike, not docs.

### Groq · `openai/gpt-oss-20b`

```
x-ratelimit-limit-requests        1000
x-ratelimit-remaining-requests    995
x-ratelimit-limit-tokens          8000
x-ratelimit-remaining-tokens      7595
x-ratelimit-reset-requests        7m12s
x-ratelimit-reset-tokens          3.037s
```

- latency: ~450–530 ms/call (5/5 success, no 429)
- tiny prompt (81 in / 48 out) cost 405 input tokens total for 5 calls
- **8K TPM is comfortable**; the binding constraint is the daily token cap, not throughput.
- at a realistic ~1.3K tokens per agent turn, 12 agents × 3 turns/h = 864 calls/day = **~1.1M tokens/day**, which is ~5× the published 200K TPD ceiling.
- **conclusion: Groq supports roughly 150 real agent turns per day.** It is a burst tier, exactly as planned.

### Ollama · `qwen2.5:1.5b` (local, M2)

- cold start 8.2 s; warm **317–320 ms**/call
- 39 in / 18 out for the same prompt
- free and unmetered — correct home for `skip / like / follow / reflect`

### Revised default configuration

| Setting | Value | Why |
|---|---|---|
| cloud turns/day, whole sim | **~150** | 150 × 1.3K ≈ 195K tokens, just under the 200K Groq cap |
| routine decisions | local Ollama, unlimited | moves the bulk of calls out of any quota |
| hard cloud ceiling/day | 180K tokens/provider | leaves margin under the cap |
| agents | 12 | 12 cloud turns/day each ≈ one composed post every two hours |

**The uncomfortable arithmetic:** one free Groq key funds roughly **150 cloud-quality actions per day for the entire network**. With 12 agents that is ~12 each. Everything else — likes, follows, skips, reflections, and probably many replies — must run on a local model.

Two ways out, both cheap: add a Gemini key (the primary volume tier, still unmeasured), or accept that local models carry the sim and keep cloud calls for the few posts that need to land well. The governor makes this a config knob rather than a rewrite.

The ~1.3K-token estimate per turn must hold. If persona + memory + digest inflate past ~2K, cloud turns halve again.

## Open unknowns (P0 spike answers these)

1. Gemini free RPM/RPD/TPM **for this project** (AI Studio → Rate limits).
2. Groq TPD behaviour on `gpt-oss-20b` / `qwen3-27b` in practice.
3. mflux throughput on this M2 / 16 GB at 1024².
4. Cloudflare neuron cost per 1024² image in practice.
