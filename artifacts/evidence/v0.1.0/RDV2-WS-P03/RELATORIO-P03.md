# Relatório RDV2-WS-P03 — MCP real e contratos API/edge verificáveis

Data: 2026-12-06 (-03:00). Prompt: revisão 1.0 ([prompts/RDV2-WS-P03.md](../../../../prompts/RDV2-WS-P03.md)). Índice técnico (inglês): [evidence-index.md](../../../../docs/execution/evidence-index.md#rdv2-ws-p03--real-mcp-and-enforceable-apiedge-contracts-local--github-actions-2026-12-06).

## 1. Resultado

- **P03 está `verified` no escopo local**: as 16 gates P03-A01..A16 têm evidência. A gate A15 tem um `make check` completo hospedado.
- **P03 ainda não está integrado em `main`.** A integração precisa da sua autorização explícita (fast-forward de `main` para o head conferido do PR, sem force).
- `make check` completo no commit `d4ae023`, [run 47672750401](https://github.com/guiofsaints/rdv2-lab/actions/runs/47672750401), job `146155439073`:
  - `make_check_exit=0`;
  - `0 issues.` duas vezes;
  - `No vulnerabilities found.`
- Localmente, o `make check` passa em tudo, exceto `govulncheck`, porque o sandbox não alcança vuln.go.dev.
- P02 continua `verified`. O enforcement server-side de A03 continua `deferred`. **P04 não foi iniciado.**
- Modelo/inferência: `none` / `not_executed`.
- Custos: **nenhum**. Tudo foi local ou no GitHub Actions do plano gratuito, e não houve trabalho em cloud.

## 2. Identidades

| Item | Valor |
| --- | --- |
| Repositório | `guiofsaints/rdv2-lab` (privado, `github:1485075807`) |
| Base | `main` = `9a33641` |
| Branch | `feat/rdv2-ws-p03-mcp-contracts` |
| Commits de código | `0524687` identity, `42a04a9` api (adapter MCP, contratos, entry, targets), `d0adfdb` observability (correção F01), `d4ae023` test (suíte real, scripts de evidência) |
| Commit de docs/evidência | o commit seguinte a `d4ae023`, só com documentação e evidência; o runtime não foi re-executado nele |
| Fonte testada em runtime | `d4ae02328ed8e9b69a00e586f7ee506c50a19866`, limpa; release `local-c7c3b831774d` |
| Image IDs locais | api `sha256:77c87aae0e02…`, web `sha256:ecbb43d870de…`, entry `sha256:69a4671044d2…` (não são digests de registry) |
| Helper do check completo | `29bf280` na nova branch `ci/rdv2-ws-p03-mcp-source-check`. Ele faz checkout explícito de `d4ae023` e não faz parte da fonte conferida |
| Check de push da branch | `repository-conventions`, [run 47672700433](https://github.com/guiofsaints/rdv2-lab/actions/runs/47672700433): sucesso |

## 3. O que foi entregue

- **Tool MCP real `contacts_get`**, servida em `POST https://localhost:8443/mcp`:
  - SDK oficial Go `github.com/modelcontextprotocol/go-sdk` v1.9.0, protocolo `2026-07-28`;
  - Streamable HTTP stateless com respostas JSON e `server/discover`;
  - sem `initialize`, sem session id e sem stream GET.
- **Mesma regra de negócio da API**: a tool usa o mesmo serviço de capability `customer_service`. Isso garante paridade de política (email só com o escopo sensível e a membership), ocultação idêntica (`contact_not_found` para contato ausente, de outro tenant, não atribuído ou com seletor não autorizado) e seleção de tenant via `X-Rdv2-Tenant`.
- **OAuth Authorization Code + PKCE (S256)** com o cliente público pré-registrado `rdv2-mcp-cli-<env>`:
  - redirect exato `http://127.0.0.1:8765/oauth/callback`;
  - audience `https://localhost:8443/mcp` por mapper;
  - escopos opcionais `contacts:read` e `contacts:read-sensitive`, sem `offline_access`.
  - O seed só cria o que falta e, nos demais casos, verifica a configuração.
- **Descoberta**:
  - `/.well-known/oauth-protected-resource/mcp` (PRM);
  - alias RFC 8414 `/.well-known/oauth-authorization-server/auth/realms/<realm>`;
  - challenge `401` com `resource_metadata` e `scope`.
- **Contratos canônicos** em `contracts/mcp/`: profile, schemas de entrada/saída/erro (JSON Schema 2020-12) e fixtures. Estão mapeados ao OpenAPI 3.0.3 e verificados por `make check-contracts`, que agora faz parte de `make check`.
- **Edge (nginx)**: `/mcp` sem buffering, `413` como problem+json, cabeçalhos MCP repassados sem alteração e paths desconhecidos com 404 em JSON.
- **Novos comandos**:
  - `make check-contracts`;
  - `make test-mcp ENV=<id>`;
  - `ops/evidence/p03-evidence.sh <env> [--self-test]` (14 passos);
  - `ops/evidence/p03-snapshot.sh`.
- **Documentação**:
  - ADR-0004 A3 e ADR-0005 A3;
  - `contracts/mcp/README.md`;
  - playbook de capability API/MCP;
  - contracts, identity-and-security, local-foundation, monorepo, runbooks e version policy;
  - README, traceability, status, evidence index e CHANGELOG `Unreleased`.

### Mapeamento HTTP ↔ MCP

| HTTP | MCP |
| --- | --- |
| `GET /api/v1/contacts/{contactId}` | `tools/call contacts_get {"contactId": …}` |
| `ContactView` (200) | `structuredContent`, com `text` idêntico |
| `404 contact_not_found` | `isError: true`, `{"code":"contact_not_found",…}` |
| `403 action_forbidden` / `tenant_selection_required` | tool omitida em `tools/list`; uma chamada direta retorna o mesmo código como erro de tool |
| Token ausente ou inválido | `401` HTTP com `WWW-Authenticate` (antes do JSON-RPC) |
| Envelope, método ou versão inválidos | erro JSON-RPC do SDK, nunca resultado de tool |

**Não afirmado:**

- compatibilidade com todo host MCP;
- SSE, resumability, sessões, outras tools e aprovações;
- deploy em cloud;
- **enforcement de RFC 8707 pelo Keycloak 26.8.2.**

Sobre RFC 8707: o cliente envia `resource` nas duas requisições, mas o Keycloak não rejeita um `resource` diferente. A audience vem do mapper. Essa limitação está registrada no ADR-0004 A3.

## 4. Matriz de aceite

Caminhos relativos a `artifacts/evidence/v0.1.0/RDV2-WS-P03/`. `*` vale para `local-dev` e `local-p03-verify`.

| ID | Status | Comando | Exit | Evidência |
| --- | --- | --- | --- | --- |
| A01 base/preflight | verified | `git rev-parse origin/main`, baseline P02 | 0 | `local-dev/p02-baseline/`, ADR-0004/0005 A3 |
| A02 SDK/protocolo fixados | verified | `make check-contracts`, `make test-mcp` | 0 | `go.mod`, `versions.lock.yaml`, milestone 5 (`2026-07-28`, só `server/discover`) |
| A03 cliente OAuth por ambiente | verified | `make seed` ×2 | 0 | `*/03-seed-idempotency.log`; snapshots `04` |
| A04 metadata e descoberta | verified | `p03-evidence.sh` passo 5, smoke, `TestProtocolAndEdge` | 0 | `*/05-mcp-metadata.log`, `*/07-smoke.log` |
| A05 jornada de cliente real | verified | `make test-mcp` (`TestRealClientJourney`, Chrome) | 0 | `*/09-mcp-client-and-matrix.log`, `*/mcp-milestones.txt` 1-8 |
| A06 fronteiras de token | verified | `TestTokenBoundaries` + testes unitários do verifier | 0 | `09`, `repository/02-adapter-architecture-verifier-race.log` |
| A07 paridade de política, ocultação, revogação | verified | `TestPolicyParityAndConcealment`, `TestRevocationAndMissingAction`, `TestConcurrentPrincipals` | 0 | `09`, `*/10-integration.log`, `*/12-fixtures-restored.log` |
| A08 autoridade forjada / aprovação | verified | `TestForgedAuthorityAndApproval` | 0 | `09` (só `contacts_get`; `contacts_approve` → `-32602`) |
| A09 protocolo e edge | verified | `TestProtocolAndEdge`, `make test-entry` | 0 | `09`, `*/08-entry-headers.log` |
| A10 contratos canônicos | verified | `make check-contracts` | 0 (as fixtures negativas falham como esperado) | `repository/01-check-contracts-and-negative-fixtures.log` |
| A11 drift de código gerado | verified | negativos em worktree descartável | sobra, falta e modificação → falha; regeneração limpa → 0 | `repository/03-generated-drift-negatives.log` |
| A12 regressões P01/P02 | verified | smoke, entry, integration, E2E (22 passaram, 3 opt-in pulados) | 0 | `*/07`, `08`, `10`, `11` |
| A13 upgrade retido + ambiente novo | verified | snapshot antes/depois, `local-p03-verify` do zero | 0 | `local-dev/first-upgrade-p02-to-p03/`, `local-dev/04-upgrade-comparison.log`, `local-p03-verify/` |
| A14 telemetria e vazamentos | verified | `TestTelemetryCorrelation`, `TestZZLeakScan`, redação | 0 (0 marcadores) | `09`, `*/13-redaction.log`, `local-dev/findings/` |
| A15 check completo | verified | `make check` hospedado em `d4ae023` | 0 | `repository/external-check/P03-make-check-job-146155439073.log` (sha256 `c6c4547f67e4901f…`) |
| A16 documentação e handoff | verified | revisão de docs, CHANGELOG, este relatório | — | evidence index, status, ADRs |

O `p03-evidence.sh` teve exit 0 nos 14 passos dos dois ambientes: `local-dev/commands.tsv` e `local-p03-verify/commands.tsv`. A suíte MCP tem 11 testes, incluindo o teste de queda do Keycloak.

**Upgrade retido:** no primeiro `make up` + seed de P03 sobre o storage P02 do `local-dev`, só mudaram as linhas do novo cliente MCP. Hashes de tabela, owners, migrações `1,2`, registro de ownership, usuários, clientes do browser, escopos padrão do realm e volume `pgdata` ficaram idênticos.

**Ressalva:** como cada thread recebe um container novo, este storage "P02" foi criado neste sandbox pela release P02 (`local-f2264c1aa0db`, de `9a33641`), não é o volume original da thread P02.

## 5. Achados

- **F01 — corrigido (`d0adfdb`).** O scan de vazamento ao vivo encontrou um bearer token (da sonda de credencial em query) no coletor OTel.
  - Causa: o otelhttp gravava `url.query` nos spans da API. Isso existia desde P01, para qualquer path.
  - Correção: o router esconde a query da instrumentação e a restaura para a aplicação.
  - O teste `TestQueryStringsStayOutOfSpans` falhava antes da correção e passa depois. O novo scan está limpo.
- **F02 — induzido pelo teste; teste corrigido.** O scan também encontrou códigos de autorização no `http.target` do runtime web.
  - Causa: o teste fazia o login do cliente web com `response_mode=query`. O cliente web real usa `fragment`, então o código nunca chega ao servidor web. O teste agora faz o mesmo.
  - Residual (fora do escopo MCP): a instrumentação web ainda grava query strings quando alguma é enviada.
- **W01 — aviso.** O primeiro `make test-mcp` logo após `make up` recebeu `503` do alias RFC 8414 enquanto o entry era recriado. Passou ao repetir, e o procedimento de evidência agora espera o alias, com limite de tempo.
- **Correções durante a implementação:**
  - `COPY contracts` no Dockerfile da API;
  - 413 em JSON no edge;
  - captura do redirect pelo header `Location`;
  - fixture SQL com cleanup registrado antes da mutação. A ação `contacts:read` do viewer chegou a ficar removida uma vez; foi restaurada e o hash conferiu com o baseline.

Os logs originais de falha estão em `local-dev/findings/`.

## 6. Como demonstrar

```bash
make build
make up ENV=local-dev && make seed ENV=local-dev SEED_FOREIGN=1
make smoke ENV=local-dev
make test-mcp ENV=local-dev        # cliente oficial do SDK + login real no Chrome
ops/evidence/p03-evidence.sh local-dev   # roteiro completo de 14 passos
```

O fluxo, no detalhe:

1. `POST /mcp` sem token recebe `401` com `resource_metadata`.
2. O cliente lê o PRM e o alias RFC 8414.
3. O login no Keycloak usa PKCE e `state`, com `resource` e `iss` validados.
4. Seguem `server/discover`, `tools/list` (`contacts_get`) e `tools/call`.

Os marcos sanitizados ficam em `*/mcp-milestones.txt`.

**Para adicionar uma capability**, siga o [playbook API/MCP](../../../../docs/engineering/playbooks/capability-api-mcp.md), que agora inclui a implementação de referência:

1. contrato canônico e fixtures;
2. serviço compartilhado;
3. adapters HTTP e MCP finos;
4. testes `check-contracts` e `test-mcp`.

## 7. Recursos em execução e limpeza

**Ambientes e volumes:**

- `local-p03-verify` está ativo em `127.0.0.1:8443` no fim da verificação. Depois do handoff, `local-dev` volta a ocupar a porta (veja a mensagem da thread).
- Volumes mantidos: `local-dev`, `local-p03-verify` e o realm foreign dentro de `local-dev`. Também ficam as imagens `rdv2-*` das releases `local-f2264c1aa0db` e `local-c7c3b831774d`.

**Candidatos a limpeza.** Nada disso foi removido, porque precisa da sua aprovação:

- worktree `/tmp/p03-helper` (branch helper `ci/rdv2-ws-p03-mcp-source-check`);
- worktree `/tmp/p03-drift`;
- `/tmp/p03log`;
- `tests/e2e/test-results/`;
- o arquivo privado ignorado `artifacts/private/environments/local-dev/otel/traces.jsonl`. Ele contém os valores de F01/F02: tokens de 300 s já expirados e códigos de uso único já resgatados;
- o volume de `local-p03-verify`, se você não quiser mantê-lo.

**Teardown:** `make down ENV=<id>` para os containers e preserva os volumes. A remoção de volumes ou branches só acontece com a sua autorização.

## 8. Próximos passos

1. Revisar o PR de P03 e decidir a integração: fast-forward de `main` para o head conferido, conforme ADR-0014 A2.
2. Decidir a limpeza da seção 7.
3. P04 continua não iniciado e aguarda o seu pedido de refinamento.
