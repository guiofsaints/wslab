# RDV2-WS-P07 — live model: selection and price provenance (2026-12-09)

Status: **selected and confirmed from model metadata, without inference.** The first version of this file (kept below) was a proposal from documentation only. With the owner's approval (decision card, 2026-12-09 19:49 UTC) the Vertex AI API was enabled through a reviewed plan, and the publisher model metadata was read in `us-central1` and `southamerica-east1` ([`../gates-closeout/vertex.txt`](../gates-closeout/vertex.txt)): `gemini-3.5-flash-lite`, `gemini-3.1-flash-lite` and `gemini-2.5-flash-lite` answer GA in `us-central1` and 404 in `southamerica-east1`. **Selected: `gemini-3.5-flash-lite` in `us-central1`** (regional prices below). `gemini-2.5-flash-lite` is not selected: the Vertex AI model lifecycle lists its retirement on 2026-10-20 although its metadata still answers. No Vertex AI call that runs a model was made in P07, and no identity holds a Vertex role: the grant to the worker identity of `main`, the operator-written live binding and the first measured call are P08 steps ([ADR-0011](../../../../../../docs/architecture/adr/0011-bounded-maestro-and-trust.md) A3, [ADR-0015 A4](../../../../../../docs/architecture/adr/0015-cloud-study-target-topology-and-public-access.md)).

## Original proposal (kept as history)

| Item | Proposed | Why |
| --- | --- | --- |
| Model | Gemini 3.5 Flash-Lite (the generally available Flash-Lite generation on the price list; its documentation presents it as the replacement for Gemini 2.5 Flash on simple workloads) | The reference journey makes one bounded proposal from one contact read: at most 512 output tokens per call. The smallest current GA text model is enough and keeps the worst case in cents. |
| Endpoint | The regional endpoint closest to the study if the model is offered in `southamerica-east1`, otherwise the `global` endpoint | Data in the study is synthetic, so the global endpoint is acceptable; the regional price is 10 % higher (below). P08 records which one the project can actually call. |
| Mode by environment | `vertex` only on `main` through the single study-wide permit; preview and staging stay on the deterministic mock | Unchanged from ADR-0011 and ADR-0015. |

Things the adapter owner must check in P08 before the first call, from the model's documentation page: this generation ignores custom temperature, top-K and top-P values, rejects custom frequency and presence penalties with an error, and rejects a request whose last input turn has the model role. Its default thinking level is `MINIMAL`; reasoning tokens are billed as output.

## Published price (read 2026-12-09)

Source: Google Cloud generative AI price list, `https://cloud.google.com/model-garden/pricing` (the address `https://docs.cloud.google.com/vertex-ai/generative-ai/pricing` redirects there). Standard tier, text, prompts up to 200K tokens, USD per 1,000,000 tokens; output includes reasoning tokens.

| Endpoint | Input | Cached input | Output |
| --- | ---: | ---: | ---: |
| `global` | 0.30 | 0.03 | 2.50 |
| any other location (10 % more for Gemini 3 and later GA models since 2026-07-01) | 0.33 | 0.033 | 2.75 |

For comparison on the same page and date: Gemini 3.1 Flash-Lite 0.25 / 0.025 / 1.50 (global), Gemini 3.5 Flash 1.50 / 0.15 / 9.00 (global). The page was read through a documentation fetch that returns a stored copy; P08 reads the page again on the day it writes the rate card.

## Worst-case cost of one execution under the P05 bounds

The durable budget `followup-budget@2` allows at most three model attempts, 512 output tokens per attempt (1,536 per execution) and a reserved input bound of 18,432 tokens per attempt (55,296 per execution).

| Endpoint | Input, 55,296 tokens | Output, 1,536 tokens | Worst case per execution |
| --- | ---: | ---: | ---: |
| `global` | US$ 0.0166 | US$ 0.0038 | **US$ 0.0204** |
| other location | US$ 0.0182 | US$ 0.0042 | **US$ 0.0225** |

This is an upper bound from reservations, not a measurement: a real attempt uses far fewer input tokens, and whether the output limit also caps reasoning tokens for this model has to be observed in P08. One hundred live executions at the bound cost about US$ 2.25. No spending cap is implied; the study-wide permit and the per-execution budgets are the controls.

## What P08 has to record to close this

1. A first call with the `main` workload identity confirms that `gemini-3.5-flash-lite` can be called in `us-central1` (P07 confirmed it from metadata only), and the model lifecycle page is read again for its retirement date.
2. The rate card (`maestro.RateCard`: version, model, region, as-of date, source URL, integer micro-prices) written from the price page as read that day.
3. The first live execution's reported usage next to its reservation, in the usage ledger.
