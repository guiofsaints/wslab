# Relatório final do estado atual — RDV2 (`rdv2-lab`)

Data: 2026-12-08 (horários em -03:00, salvo indicação). Pedido: "Entregue todas as branches, teste, gere um relatório final do momento atual, se necessário faça correções e limpe as branches." (2026-12-07 23:56 -03:00).

## 1. Resultado

- **Tudo o que estava pendente foi entregue no `main`.** O `main` avançou por fast-forward de `2428e3a` para `014b06f2c6847d53db37f6202a1b43f562a6ca39`, sem force e sem merge commit. Isso integrou o [PR #9](https://github.com/guiofsaints/rdv2-lab/pull/9) (registro da integração do P05) e o [PR #10](https://github.com/guiofsaints/rdv2-lab/pull/10) (RDV2-WS-P05-CORRECTIONS e os ajustes da sua revisão). Os dois aparecem como merged às 00:00:06. Nenhuma branch de produto ficou fora do `main`.
- **O estado entregue passou nos testes.** O `make check` completo rodou no próprio `014b06f` (run 47975470479): exit 0, `0 issues.` duas vezes e `No vulnerabilities found.`. A release do `main` (`local-054999720298`) foi construída e implantada no `local-p05-verify` (schema 8). Nela, `make smoke`, `make test-maestro` e `make test-observability` terminaram com exit 0.
- **Nenhuma correção de produto foi necessária.** A única correção é documental: o `README.md` ainda apresentava o P04 como incremento atual, e o `status.md` e o plano ainda diziam que o PR #10 não estava integrado. Os dois foram atualizados.
- **Limpeza das branches: aguarda a sua confirmação.** A API REST de refs é recusada pelo proxy do agente (HTTP 403). A exclusão via `git push --delete` ficou retida pelo controle de permissões do agente, que pediu a sua confirmação explícita. As 20 branches além do `main` estão inventariadas com SHA no §5 e continuam existindo até você confirmar.
- **Marco v0.1.0: não está `VERIFIED`.** P01 a P05 estão verificados no escopo local e integrados. P06 (aceitação local e ciclo efêmero), P07 (fundação GCP) e P08 (aceitação remota) não começaram. Por isso os gates obrigatórios remotos (PLT, REL, REC, AI-01 live, OBS remotos e FIN) continuam `planned`.

## 2. Identificadores e acesso

| Item | Valor |
| --- | --- |
| Repositório | <https://github.com/guiofsaints/rdv2-lab>, privado (`github:1485075807`), branch padrão `main` |
| `main` | `014b06f2c6847d53db37f6202a1b43f562a6ca39`, 102 commits, linear |
| Fonte de código testada em runtime | `15bfe1f95a184efe024c9fa394ee5b8e62acb4ae`. `15bfe1f..014b06f` só muda documentação e evidência. |
| Release local do `main` | `local-054999720298` (digest de conteúdo `sha256:054999720298…`, 388 entradas, fonte limpa). O id difere de `local-f8eb80183b4e` (`15bfe1f`) porque `docs/` entra no digest; o código é o mesmo. |
| Contrato e schema | contrato HTTP/MCP `0.4.0`; migrações `00001`–`00008`; `schemaVersion` 8 |
| Acesso local | entrada `https://localhost:8443` (um ambiente por vez); Grafana em `127.0.0.1:3300`; senhas das fixtures em `artifacts/private/environments/<env>/` (fora do Git) |
| GCP | nenhum projeto criado (P07) |
| Tags e releases | nenhuma |

## 3. Integração (PR #9 e PR #10)

Registro: [`RDV2-WS-P05/integration-final/01-preflight-and-integration.log`](RDV2-WS-P05/integration-final/01-preflight-and-integration.log).

| Verificação | Resultado |
| --- | --- |
| `origin/main` antes | `2428e3a`, ancestral do head `014b06f` |
| Commits e merges | 28 commits, 0 merge commits |
| Checks no head do PR | `repository-conventions` verde (runs 47959312110 e 47959319197); PR #10 `mergeable_state=clean` |
| `make check` completo da fonte testada | `15bfe1f`, run 47954250698, exit 0 |
| Push | `git push origin 014b06f…:refs/heads/main` às 23:59–00:00; o hook pre-push confirmou o CHANGELOG do intervalo |
| Leitura de volta | `main` = `014b06f`; PR #9 e PR #10 `merged` às 00:00:06; check de push do `main` (run 47975297756) verde |

## 4. Testes do estado entregue

| Teste | Alvo | Resultado | Evidência |
| --- | --- | --- | --- |
| `make check` completo (contratos, Go fmt/vet/lint, testes, govulncheck, registros, prettier, eslint, tsc, testes web, fronteira web, drift gerado, convenções) | `main` `014b06f`, GitHub Actions (helper `707aa2e`) | exit 0; `0 issues.` ×2; `No vulnerabilities found.` | [`03-make-check-hosted-main-014b06f-run47975470479.log`](RDV2-WS-P05/integration-final/03-make-check-hosted-main-014b06f-run47975470479.log) |
| `make build` + `make up` | `local-p05-verify`, release `local-054999720298` | exit 0; `/version` com `sourceRevision` `014b06f`, `sourceState` `clean`, schema 8 `ready` | [`local-p05-verify/01-up.log`](RDV2-WS-P05/integration-final/local-p05-verify/01-up.log) |
| `make smoke` | idem | exit 0, 10 PASS, 0 FAIL | [`02-smoke.log`](RDV2-WS-P05/integration-final/local-p05-verify/02-smoke.log) |
| `make test-maestro` (unidade, integração, crash real do worker e queda real do banco) | idem | exit 0, 19 PASS, 0 FAIL | [`03-test-maestro.log`](RDV2-WS-P05/integration-final/local-p05-verify/03-test-maestro.log) |
| `make test-observability` (ingestão LGTM, dashboards, queda do coletor, redação e cardinalidade) | idem | exit 0, 4 PASS, 0 FAIL | [`04-test-observability.log`](RDV2-WS-P05/integration-final/local-p05-verify/04-test-observability.log) |

Os logs locais foram varridos contra os valores secretos do ambiente (0 ocorrências) e contra padrões de token, chave e senha (0 ocorrências).

O que **não** rodou de novo nesta entrega, por ser a mesma fonte de código já verificada em `15bfe1f`: o procedimento de 19 passos `ops/evidence/p05-evidence.sh`, `make test-workflows`, `make test-mcp` e a suíte de integração completa. Eles passaram 19/19 em `15bfe1f` no `local-dev` retido (rodada 5 do relatório de correções).

Antes do `make up`, o daemon Docker do container estava parado (provável reinício do container do agente). Ele foi religado, e o Temporal precisou de um segundo `make up` para ficar saudável (comportamento já conhecido). Nada foi apagado.

## 5. Branches

Inventário completo antes da limpeza, com classificação e PRs: [`02-branch-inventory-before-cleanup.log`](RDV2-WS-P05/integration-final/02-branch-inventory-before-cleanup.log). Tentativa de exclusão: [`04-branch-cleanup.log`](RDV2-WS-P05/integration-final/04-branch-cleanup.log).

**Branches de trabalho contidas no `main` (11): podem ser apagadas sem perda.**

| Branch | SHA | PR |
| --- | --- | --- |
| `p01/local-foundation` | `304864c` | — (P01) |
| `feat/rdv2-ws-p02-identity-authorization` | `717cd5f` | — (P02) |
| `fix/rdv2-ws-p02-a-closeout-corrections` | `183a825` | #1, #2 |
| `fix/rdv2-ws-p02-build-ref-safety` | `a8404d6` | #3 |
| `docs/rdv2-ws-p02-closeout-integration-record` | `9a33641` | #4 |
| `feat/rdv2-ws-p03-mcp-contracts` | `cfe26c7` | #5 |
| `feat/rdv2-ws-p04-durable-journey` | `13a66e3` | #6 |
| `docs/rdv2-ws-p04-integration-record` | `2e0f8f4` | #7 |
| `feat/rdv2-ws-p05-bounded-maestro-observability` | `2428e3a` | #8 |
| `docs/rdv2-ws-p05-integration-record` | `a40a624` | #9 |
| `fix/rdv2-ws-p05-review-corrections` | `014b06f` | #10 |

(`fix/rdv2-ws-p02-a-closeout-corrections` serviu a dois PRs.)

**Auxiliares de verificação (9): não vão para o `main`.** Cada uma tem só um workflow `.github/workflows/*-check-once.yml` que roda o `make check` completo numa fonte exata. Os runs e os logs continuam no GitHub e em `artifacts/evidence/`.

| Branch | SHA | Verificou |
| --- | --- | --- |
| `verification/p01-check-4ade523` | `06bf3ce` | `4ade523` (run 47582551395) |
| `ci/rdv2-ws-p02-fixed-source-check` | `0e0f303` | `717cd5f` |
| `ci/rdv2-ws-p02-a-corrected-source-check` | `c8405a1` | `1b6d40c` |
| `ci/rdv2-ws-p02-closeout-maintenance-check` | `dcb7b5a` | `6fa5568` |
| `ci/rdv2-ws-p03-mcp-source-check` | `29bf280` | `d4ae023` |
| `ci/rdv2-ws-p04-durable-journey-source-check` | `996b7c6` | `3381411` |
| `ci/rdv2-ws-p04-corrections-source-check` | `2662644` | `cda0c0e`, `d07e17f` |
| `ci/rdv2-ws-p05-source-check` | `4ea9942` | `8edfd91`, `e391555` |
| `ci/rdv2-ws-p05-corrections-source-check` | `707aa2e` | `320b422`, `6de8264`, `4c45322`, `15bfe1f`, `main` `014b06f` |

Total: 11 + 9 = 20 branches além do `main`.

**Situação:** nenhuma branch remota foi apagada até este registro, pelo motivo do §1. Depois de apagadas, uma branch auxiliar pode ser recriada a partir do SHA enquanto o GitHub mantiver o objeto, e um novo `make check` hospedado só precisa de uma branch auxiliar nova. As branches locais deste container seguem a mesma decisão.

## 6. Estado do projeto

| Incremento | Estado | Integração |
| --- | --- | --- |
| RDV2-WS-P01 — fundação local | `verified` (2026-12-05) | `304864c` |
| RDV2-WS-P02 — identidade e autorização (+ P02-A, closeout) | `verified`; enforcement server-side das convenções (A03) `deferred` (GitHub Pro) | PRs #1–#4 |
| RDV2-WS-P03 — MCP real e contratos | `verified` no escopo local | PR #5 |
| RDV2-WS-P04 — jornada durável | `verified` no escopo local, após as correções do PR #6 | PRs #6–#7 |
| RDV2-WS-P05 — Maestro limitado, OTel/LGTM, auditoria e uso | `verified` no escopo local, após RDV2-WS-P05-CORRECTIONS e os ajustes da revisão do PR #10 | PRs #8–#10 |
| RDV2-WS-P06 — aceitação local e ciclo efêmero | `planned` | — |
| RDV2-WS-P07–P08 — GCP, entrega e aceitação remota | `planned` | — |

**Matriz de aceitação do marco** (`docs/delivery/acceptance.md`): nenhuma linha obrigatória mudou para `verified`, porque as contribuições locais não fecham gates que exigem evidência remota. As contribuições locais registradas são: MCP-01 e WS-02 (P03); RUN-01..03, SEC-03 e a parte local de AI-02 (P04); as partes locais de AI-02, OBS-01..03 e FIN-02 (P05). Ainda não cobertos: PLT-01..05, REL-01/02, REC-01, AI-01 live, SCL-01 (KEDA), FIN-01, LIFE-01 e DOC-01. Estado do marco: **implementação útil com o subconjunto local verificado**; nada está bloqueado. O próximo gate é o P06, que precisa passar antes de qualquer provisionamento pago.

## 7. Custos

- GCP: nenhum recurso, nenhum custo.
- Inferência: nenhuma chamada paga. Só o modelo determinístico `mock` e um transporte local controlado. O Vertex não foi executado.
- GitHub: repositório privado no plano gratuito. Os `make check` hospedados consomem minutos do GitHub Actions (cerca de 8 minutos por run; o desta entrega levou de 00:01:19 a 00:09:36). O consumo total do mês não foi medido aqui.

## 8. Recuperação, rollback e teardown

- **Local:** `make down ENV=<id>` para o runtime e preserva volumes, segredos, certificados e evidência. As migrações são aditivas. A `00008` só corrige dados e tem `Down` sem efeito, de propósito (reabrir o rastreio poderia tratar como não enviada uma tentativa possivelmente enviada).
- **Procedimentos de recuperação exercitados localmente:** `make reconcile-execution`, `make live-permit` e `make resolve-live-permit` (resolução positiva só em fixtures; ver §9).
- **Não demonstrado ainda:** rollback remoto A→B→A (REL-02), restauração lógica em alvo separado (REC-01) e teardown seguro do projeto GCP (LIFE-01). Ficam com P06–P08.
- **Volumes deste container:** o container do agente é efêmero. Os volumes `rdv2-*`, as imagens e os diretórios em `/tmp` somem quando ele é recolhido. O código e a evidência estão no Git.

## 9. Limitações em aberto

1. Só o modelo `mock`; Vertex live, GCP, KEDA e o caminho remoto não foram executados.
2. A resolução positiva do live permit só foi exercitada em fixtures, porque o vínculo live só aceita o ambiente registrado `main`.
3. A fonte de "aposentadoria" do worker é local (`docker inspect`); em nuvem será outra (ADR-0011 A4).
4. A `00008` também tira o rastreio de reservas não confirmadas do runtime atual que existam no upgrade; o permit delas fica bloqueado até uma decisão humana. Nos ambientes locais, só atingiu tentativas `mock` `unknown`, sem permit.
5. Os procedimentos históricos `p03-evidence.sh` e `p04-evidence.sh` mantêm a leitura de logs e de export antiga (não foram alterados para evitar refactor fora do escopo).
6. O race detector não roda na suíte de integração (a imagem do tester não tem toolchain C).
7. O gRPC interno do Temporal roda sem TLS no Compose local.
8. O enforcement server-side das convenções (A03) está `deferred`: `main` não é protegido no plano atual, e quem integra confirma os checks à mão.
9. Detalhes e as limitações de cada incremento: relatórios `RDV2-WS-P05/corrections/RELATORIO-P05-CORRECTIONS.md` §5 e §12 e os relatórios anteriores de P01–P04.

## 10. Recursos retidos neste container

Nada além das branches foi pedido para limpeza, então nada foi removido.

| Recurso | Observação |
| --- | --- |
| Ambiente `local-p05-verify` | em execução, release `local-054999720298` |
| Ambiente `local-dev` | parado; volumes retidos (schema 8) |
| Volumes `rdv2-local-p05-fresh_*`, `rdv2-local-p05c-fresh_*`, `rdv2-local-p05c-fresh2_*` | rodadas anteriores do P05; candidatos a limpeza |
| Imagens `rdv2-*` | 14 releases locais; candidatas a limpeza, exceto `local-054999720298` |
| Worktrees `/tmp/p05-base`, `/tmp/p05-helper`, `/tmp/p05c-helper` | cópias de trabalho de auxiliares; candidatas a limpeza junto com as branches |
| `/tmp/p05` (2,7 GB), `/tmp/p05c`, `/tmp/p05d`, `/tmp/p05-genai`, `/tmp/final-tests` | logs e rascunhos de trabalho; a evidência relevante já está em `artifacts/` |

## 11. Como demonstrar e como continuar

Demonstração local (README, seção "Onboarding sequence"):

```sh
make doctor
make bootstrap ENV=local-dev && make trust
make build && make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
make smoke ENV=local-dev
make test-mcp ENV=local-dev        # cliente MCP real com OAuth no navegador
make test-workflows ENV=local-dev  # jornada durável
make test-maestro ENV=local-dev && make test-observability ENV=local-dev
```

Depois, abra `https://localhost:8443` (login real no Keycloak) e o Grafana em `127.0.0.1:3300`. Para adicionar uma capacidade, siga o README (seção "Extending"), o [guia da fundação local](../../../docs/engineering/local-foundation.md) e o playbook [`capability-api-mcp.md`](../../../docs/engineering/playbooks/capability-api-mcp.md): contrato canônico antes do código, `make generate` e `make check`.

## 12. Próxima ação

1. Confirmar no cartão a exclusão das branches remotas (§5).
2. Decidir sobre a limpeza dos recursos do §10 (opcional; o container é efêmero).
3. Avaliar as limitações do §9 e pedir o refinamento do RDV2-WS-P06.
