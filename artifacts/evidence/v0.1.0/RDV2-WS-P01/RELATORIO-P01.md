# Relatório RDV2-WS-P01 — Fundação local executável e contrato de ambiente

> **Nota de revisão (2026-12-05, RDV2-WS-P01-CLOSEOUT):** este relatório é o registro histórico da primeira execução e foi mantido como estava. A revisão corretiva encontrou quatro defeitos que ele não mostra (F01 cabeçalhos de confiança no `location /` do entry, F02 nomes de principal não suportados aceitos, F03 helpers de evidência que podiam reportar sucesso após falha, F04 documentos ativos desatualizados). Portanto o `govulncheck` **não** era o único problema restante. Correções, nova evidência e matriz A01-A13 atualizada: [RELATORIO-P01-CLOSEOUT.md](../RDV2-WS-P01-CLOSEOUT/RELATORIO-P01-CLOSEOUT.md).

| Campo | Valor |
| --- | --- |
| Prompt | `RDV2-WS-P01`, revisão 1.0 ([texto](../../../../prompts/RDV2-WS-P01.md)) |
| Execução | 2026-12-05, 17:37 a 18:35 (America/Sao_Paulo) |
| Repositório | <https://github.com/guiofsaints/rdv2-lab> (privado, chave `github:1485075807`) |
| Branch / commits | `p01/local-foundation`: `29afc61` (snapshot dos seus documentos), `6458c5b` (implementação), mais o commit de evidências e relatório |
| Build verificado | release `local-2b8b75c75533`, fonte `clean` em `6458c5bfd2c14415b852a62cee476b10f48599a4`, digest de conteúdo `sha256:2b8b75c7…edf6c4` |
| Ambientes | `local-dev` (principal) e `local-verify` (armazenamento novo, só para a reexecução) |
| Modelo / nuvem | não executado / não executado |
| Status P01 | **implementado e verificado localmente, exceto um subcheck bloqueado** (`govulncheck`). Pela regra do prompt, P01 ainda **não** é `verified`. |

## 1. O que foi implementado e o que dá para demonstrar

- **API Go** (`net/http` + chi) gerada a partir do contrato OpenAPI 3.0.3 com oapi-codegen (strict server) e validação em runtime: `GET /health/live`, `GET /health/ready` (consulta real ao esquema e à posse do banco; `503` problem+json com motivo seguro) e `GET /version` (identidade de ambiente, release, fonte, configuração, contrato e esquema esperado).
- **PostgreSQL real** com migrações goose ordenadas, um lock consultivo segurando a operação inteira, validação positiva do alvo antes de qualquer mudança e um registro de posse imutável por ambiente.
- **Web Next 16** (App Router, standalone) com pacote de UI (Base UI + Tailwind) e cliente TypeScript gerado; o navegador chama o Go pela mesma origem.
- **Imagens de produção** separadas para API (distroless), web e entry (Nginx), executadas pelo Compose. Só `127.0.0.1:8443` é publicado.
- **HTTPS confiável** em `https://localhost:8443` com CA mkcert do projeto (chave raiz só em `artifacts/private/`, nunca em imagem).
- **OpenTelemetry** no Go e no runtime Node do Next, com exportação real para um Collector local, propagação W3C pelo Nginx, logs estruturados correlacionados e flush limitado no desligamento.
- **Contrato de ambiente** `rdv2.environment/v1` validado, com exemplos main/preview/staging, proposta de deploy `rdv2.deployment/v1alpha1` e descritor de release `rdv2.release/v1alpha1`.
- **Contrato de comandos** `make` (help, doctor, bootstrap, trust, generate, check-generated, check, build, up, migrate, status, smoke, test-integration, test-e2e, logs, down) e um procedimento reprodutível de evidências (`ops/evidence/p01-evidence.sh`).

Tela com o ambiente pronto e degradado (banco parado): `local-dev/ui-ready.png`, `local-dev/ui-degraded.png`.

## 2. Como rodar e inspecionar

No checkout `p01/local-foundation` (Linux, macOS ou WSL 2):

```bash
corepack enable
make doctor
make bootstrap ENV=local-dev
make trust
make check
make build
make up ENV=local-dev
make status ENV=local-dev
make smoke ENV=local-dev
make test-integration ENV=local-dev
make test-e2e ENV=local-dev
curl --cacert artifacts/private/ca/rootCA.pem https://localhost:8443/version
make down ENV=local-dev
```

Para reproduzir toda a evidência: `ops/evidence/p01-evidence.sh local-dev`. No Windows, o navegador precisa confiar em `rootCA.pem` (só o certificado público) pelo `certmgr.msc` ou `Import-Certificate`, como descrito em `docs/engineering/local-foundation.md`. Esse passo no seu Windows não foi exercitado aqui; a confiança foi verificada com o Chrome do ambiente de execução.

## 3. Matriz de aceitação

Procedimento: `ops/evidence/p01-evidence.sh` em `local-dev` e depois em `local-verify` (volume novo). Cada etapa tem log e código de saída em `commands.tsv`. Todas as etapas saíram com 0, exceto `03-check` (código 2, só pelo `govulncheck`).

| ID | Resultado | Evidência principal |
| --- | --- | --- |
| A01 | ✅ Estado do repositório registrado (estava vazio/unborn; snapshot dos seus documentos virou o commit base); lacunas de fonte limitadas (seção 4) | `local-dev/00-source-and-tools.txt` |
| A02 | ⛔ **Bloqueado em um subcheck.** Lockfiles, `pnpm install --frozen-lockfile`, `go mod verify`, gofmt, vet, golangci-lint (0 issues), testes, ESLint, Prettier, tsc e builds passam. `govulncheck` falha porque o proxy desta sandbox nega `vuln.go.dev` (403). Não pulei a etapa. | `local-dev/03-check.log`, `04-build.log`, `build.env`, `source-manifest.txt` |
| A03 | ✅ OAS 3.0.3 válido; Go e TS gerados, compilados e usados; duas gerações idênticas; detecta arquivo gerado alterado, extra e ausente, e aceita arquivo novo fora das saídas geradas | `local-dev/03-check.log`, `local-dev/19-generated-drift-cases.log` |
| A04 | ✅ Banco novo inicializado pela migração real (`applied [1]`, posse criada); reexecução é no-op; 4 migradores concorrentes: 3 esperaram o lock ≥ 1,5 s e a mudança aplicou uma única vez; espera do lock limitada | `local-verify/05-up.log`, `07-migrate-rerun.log`, `09-integration.log` |
| A05 | ✅ Com o banco parado: live `200`, ready `503 database_unavailable` em ~5 ms, UI "Degraded"; volta a `200`. Esquema ausente, incompatível, posse ausente e posse de outro ambiente dão `503` com o motivo certo | `*/12-db-unavailable.log`, `09-integration.log`, `ui-degraded.png` |
| A06 | ✅ Chrome 158 (Playwright 1.65.2) carrega a página com verificação TLS ligada, assets e chamadas do cliente gerado na mesma origem, sem erros de console. Controle negativo: um nome fora dos SANs é rejeitado (`ERR_CERT_COMMON_NAME_INVALID`) | `*/10-e2e-ready.log`, `ui-ready.png` |
| A07 | ✅ Só a entry publica porta (127.0.0.1:8443); `/api*`, `/mcp*`, `/auth*`, `/.well-known/*` retornam problem+json `404`, nunca HTML do Next; `/mcpx` vai para o Next; POST/PUT/DELETE/HEAD retornam `405` com `Allow: GET` | `*/08-smoke.log` |
| A08 | ✅ `/version`, UI, `build.env`, registro e recursos OTel concordam; estado `clean` verdadeiro; posse e identidade sobrevivem a stop/start e à rodada do `local-verify`; IDs de imagem são marcados como locais, não digests | `*/08-smoke.log`, `15-restart-persistence.log`, `local-dev/18-return-after-fresh-run.log` |
| A09 | ✅ Exemplos main/preview/staging validam; ID de preview estável entre commits; slugs que colidem continuam distintos; 13 fixtures inválidas falham (inclusive main efêmero e expiração infinita) | `local-dev/03-check.log` |
| A10 | ✅ Proposta aceita RollingUpdate/Recreate e rejeita modos desconhecidos, parâmetros incompatíveis e override das restrições do worker e do dispatcher (12 fixtures); status `proposed-not-executed` | `local-dev/03-check.log` |
| A11 | ✅ Spans reais `GET /version` (rdv2-api) e `GET /` (rdv2-web) chegam ao Collector com recursos esperados e `service.instance.id` distintos; o `traceparent` controlado vira pai dos dois; log do Go com o mesmo `trace_id`; flush no SIGTERM; com o Collector fora, 20 readiness `200` (pior caso ~5 ms) e aviso `telemetry export error` no log, sem fingir sucesso | `*/11-otel-propagation.log`, `13-collector-outage.log`, `15-restart-persistence.log` |
| A12 | ⛔ **Mesmo bloqueio do A02.** A sequência documentada rodou inteira de novo em armazenamento novo (`local-verify`); o `local-dev` voltou com os dados preservados; `make up` de outro ambiente recusa a porta sem derrubar nada | `local-verify/commands.tsv`, `*/14-port-guard.log`, `local-dev/18-return-after-fresh-run.log` |
| A13 | ✅ Código, docs e ADRs consistentes; avisos introduzidos corrigidos; este relatório. Aguarda sua revisão | `docs/architecture/adr/README.md` |

**Para fechar A02/A12:** rode `make check` numa rede que alcance `https://vuln.go.dev` e me mande a saída, ou libere esse host no ambiente.

## 4. Decisões, trade-offs, lacunas e avisos

**Decisões**
- OpenAPI 3.0.3 mantido (sua decisão). As instruções do projeto citam 3.1.2; mudar exige ADR futura.
- Ciclo de vida em uma ADR nova, **ADR-0013**: main permanente, preview/staging efêmeros, IDs estáveis (`pv-<slug>-<10 hex>`), registro validado e posse positiva do banco. TTLs dos exemplos (preview 168h + 24h, staging 72h + 12h, evidência 2160h) são **propostas de laboratório**, sem scheduler.
- Repositório existente `rdv2-lab` no lugar de "criar `rdv2`", sequência local-first e propriedade pessoal com migração futura para a RD (emenda na ADR-0001).
- Inventário de bancos por ambiente no lugar dos "quatro bancos"; P01 cria só `rdv2_app` com principais migrador e runtime separados (ADR-0010).
- `make check` roda todas as etapas e falha listando as que falharam, para um bloqueio não esconder outros resultados.
- O healthcheck interno da API não gera spans nem log de acesso (só aceito via loopback), para não inundar a telemetria.

**Lacunas de fonte**
- Faltam no checkout: README raiz (criado agora), `PROJECT_INPUTS.md`, `docs/architecture/api-governance.md` e as ADRs 0013-0016 citadas nas instruções do projeto. Usei 0013 para o ciclo de vida, que é o próximo número livre aqui; se aquelas ADRs aparecerem, a numeração precisa ser reconciliada.
- `docs/platform/gcp-study-profile.md` e `release-and-recovery.md` ainda falam dos quatro bancos. Revisei e não alterei, porque pertencem a P06/P08; a emenda da ADR-0010 prevalece.

**Erros corrigidos durante a execução (resumo)**
- `go mod tidy` tinha rebaixado oapi-codegen para v2.8.2; voltou para v2.9.0 e a geração passou a respeitar o diretório de saída (o `output:` do config ignorava `-o`).
- `statement_timeout` passou da DSN para `RuntimeParams` do pgx.
- Script de geração com trap `RETURN` deixava diretórios temporários; reescrito com limpeza explícita.
- Faltava ícone da app (404 de favicon no console do navegador); adicionado `app/icon.svg`.
- Findings do golangci-lint (API depreciada `GetSwagger`, De Morgan) corrigidos; a HTTP passou a depender de uma porta `readiness`, não do adaptador de banco.

**Avisos e limitações que permanecem**
- `govulncheck` bloqueado nesta sandbox (acima).
- Rebuild do mesmo conteúdo gera o mesmo `releaseId`, mas IDs de imagem locais diferentes (timestamps de criação). Imagens bit-a-bit reprodutíveis não são afirmadas.
- O registro de posse do `local-dev` foi criado por um build de desenvolvimento anterior (`local-2f43ce6612eb`); é o histórico real e imutável daquele volume.
- Ajustes só desta sandbox, fora do repositório: mirror `mirror.gcr.io` no Docker (rate limit do Docker Hub), CA do proxy passada como segredo BuildKit (`RDV2_BUILD_EXTRA_CA`, não fica nas imagens) e CA do projeto instalada no trust store da sandbox por `make trust`.
- Os logs do Next não têm correlação por request (o Next não emite log de request); os spans do Next foram verificados.
- ESLint fica no 9 porque `eslint-plugin-react` 7.37.5 ainda não suporta o 10. A API client usa TypeScript 5.9.3 pelo peer `^5` do openapi-typescript.
- A branch `p01/local-foundation` foi enviada ao GitHub para revisão; nada foi enviado para `main`, nenhuma imagem foi publicada e nenhum PR foi aberto (o repositório ainda não tem `main` para servir de base).

## 5. Arquivos e ADRs afetados, versões

- Código novo: `apps/`, `packages/`, `internal/platform/`, `database/`, `contracts/http/`, `platform/`, `ops/`, `tests/`, `config/`, `releases/`, `Makefile`, `go.mod`/`go.sum`, `package.json`/`pnpm-lock.yaml`.
- Documentos: `README.md` (novo), `docs/engineering/local-foundation.md` (novo), `prompts/RDV2-WS-P01.md`, `config/versions.lock.yaml`, `docs/execution/status.md`, `docs/execution/evidence-index.md`, `docs/delivery/implementation-plan.md`, `docs/engineering/agent-harness.md`, `docs/reference/version-policy.md`, `docs/architecture/overview.md`, `ROADMAP.md`.
- ADRs: nova 0013; emendas A1 datadas em 0001, 0002, 0004, 0005, 0008, 0009, 0010 e 0012; notas de consequência em 0003, 0006, 0007 e 0011; registro atualizado. O texto original foi preservado.
- Versões principais: Go 1.26.11, Node 24.23.0, pnpm 10.34.9, chi v5.5.0, oapi-codegen v2.9.0, pgx v5.13.0, goose v3.30.2, OTel Go v1.48.0, Next 16.5.0, React 19.3.1, Tailwind 4.3.5, Playwright 1.65.2, PostgreSQL 18.7, Nginx 1.30.3, Collector contrib 0.166.0. Imagens por digest em `config/versions.lock.yaml`.

## 6. O que fica para P02 em diante (não iniciado)

P02: Keycloak com Code + PKCE, autorização no Go e a primeira capability. P03: MCP real. P04: Temporal, outbox e dispatcher. P05: Maestro limitado, LGTM, auditoria e uso. P06: aceite local completo, ciclo de vida efêmero automatizado (confirmar os TTLs propostos), restore. P07/P08: GCP, CI/registry, promoção, rollback e fechamento do v0.1.0.

## 7. Inventário de limpeza e permissões

Nada foi apagado. Nesta sandbox de nuvem ficam:

| Item | Tamanho aprox. | Observação |
| --- | --- | --- |
| Containers `rdv2-local-dev-*` em execução | — | `make down ENV=local-dev` para parar |
| Volumes `rdv2-local-dev_pgdata`, `rdv2-local-verify_pgdata` | 132 MB | Dados sintéticos |
| 19 tags de imagem `rdv2-*` de iterações de desenvolvimento, cache de build | ~3,4 GB imagens, ~5,7 GB cache | |
| `artifacts/private/` (CA, chaves, segredos, saídas OTel, registros de build) | 252 KB | Ignorado pelo Git; nunca publicar |
| CA do projeto no trust store da sandbox | — | Desfazer com `mkcert -uninstall` |
| `node_modules/`, `apps/web/.next/` | ~670 MB | |

**Pedido 1:** posso limpar esses itens da sandbox (exceto `artifacts/private` e os volumes, se você quiser reaproveitar)? Pelas regras do AGENTS.md só faço com sua aprovação, e listo os caminhos exatos antes.

**Pedido 2:** como a sandbox é temporária, enviei a branch `p01/local-foundation` para o GitHub, conforme a orientação de que uma branch de revisão é aceitável. Como o repositório estava vazio, o GitHub pode mostrá-la como branch padrão até existir uma `main`. Criar `main` a partir dela (ou abrir um PR depois) fica a seu critério.
