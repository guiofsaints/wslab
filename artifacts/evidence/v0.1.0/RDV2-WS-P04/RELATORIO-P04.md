# Relatório RDV2-WS-P04 — Jornada durável de referência

Data: 2026-12-06 (America/Sao_Paulo, -03:00). Prompt `RDV2-WS-P04`, revisão 1.0 ([prompts/RDV2-WS-P04.md](../../../../prompts/RDV2-WS-P04.md)). Índice técnico (inglês): [evidence-index.md](../../../../docs/execution/evidence-index.md#rdv2-ws-p04--durable-reference-journey-local--github-actions-2026-12-06).

## 1. Resultado e estado

**P04 está `verified` no escopo local e não está integrado em `main`.** Todos os critérios P04-A01..A24 têm evidência local. O `make check` completo passou na fonte final.

| Item | Estado |
| --- | --- |
| Jornada request → proposta imutável → aprovação, rejeição ou expiração pela web → follow-up interno agendado | implementado e verificado localmente |
| Engine Temporal por ambiente, outbox com lease e fencing, dispatcher, worker, `reconcile` | implementado e verificado localmente |
| Contrato `0.3.0`: HTTP (`followups`, `executions`, `decision`) e MCP (`followups_request`, `executions_get`) | implementado e verificado |
| Jornada web (pedido, acompanhamento, aprovar/rejeitar só pelo usuário humano) | implementado e verificado |
| Resíduo F02 do P03 (query string em spans da web) | reproduzido e corrigido |
| Modelo | somente `mock` determinístico (`mock-followup@1`). **Nenhuma inferência real.** |
| Efeito | registro interno de follow-up. **Nenhuma mensagem sai do sistema.** |
| Escala a zero com KEDA (SCL-01), gates remotos RUN/WS-01, GCP | **diferidos** (P06–P08) |
| Isolamento A19 | verificado só em redes Compose locais; não há autorização de engine compartilhado |

Nada está bloqueado. A integração em `main` e a limpeza dependem de você.

## 2. Linha de base, branch, SHAs e versões

- Linha de base: `origin/main` = `cfe26c7` (P03 integrado pelo PR #5). O texto antigo do status, que dizia que o P03 não estava integrado, foi corrigido.
- Branch: `feat/rdv2-ws-p04-durable-journey`, com push sem force. O link do PR está na mensagem de entrega.
- Commits de implementação: `6b81d6a` (banco), `323432b` (HTTP/MCP), `59efe76` (engine, worker, dispatcher), `ae51971` (web), `ef40707` (suíte de workflows, reconcile, procedimento de evidência).
- Correções da revisão: `4aaefde`, `7aaa9c3`, `ec8a0a5`.
- Outros commits: `7e9bdc5` (ADRs), `5c31676` (procedimento: queda do Keycloak mantida) e `3381411` (documentação e CHANGELOG).
- Commits de evidência e status vêm depois de `3381411` e não mudam código.
- **Fonte testada em runtime:** `7e9bdc5`, build limpo, release `local-835e7541e365`. `3381411` difere só em uma variável do procedimento de evidência e em documentação.
- **Fonte com `make check` completo:** `3381411`, [run 47693635922](https://github.com/guiofsaints/rdv2-lab/actions/runs/47693635922), job `146221538092`.
  - Resultado: `make_check_exit=0`, `0 issues.` duas vezes e `No vulnerabilities found.`
  - Ferramentas: Go 1.26.11, Node 24.23.0, pnpm 10.34.9.
  - Branch auxiliar nova: `ci/rdv2-ws-p04-durable-journey-source-check` (`996b7c6`).
- **Versões fixadas** (por digest, em `config/versions.lock.yaml`):
  - Temporal Server 1.32.2 `sha256:7bf69188…0670`
  - admin-tools 1.32.2 `sha256:4a95866e…a754`
  - PostgreSQL 16.16 do engine `sha256:9cd3f3bf…fa06`
  - Go SDK `go.temporal.io/sdk` v1.52.0 e API v1.64.3

## 3. Decisões de arquitetura e fronteira P04/P05

- **Divisão de responsabilidades** (ADR-0006 A2): o PostgreSQL é dono do estado de negócio, e o Temporal é dono só da orquestração. A requisição grava execução e comando `workflow.start` na mesma transação. O dispatcher leva o outbox ao Temporal.
- **Outbox:**
  - Lease de 30 s e token de fencing.
  - Cada claim gasta uma tentativa, no máximo 10, com backoff de 1 s a 30 s.
  - Um comando esgotado vai para `dead` com `attempts_exhausted` sem ser enviado.
- **Identidade estável:** `rdv2:<env>:followup:<exec>`, tipo `FollowupWorkflow@1`, sinal `followup.decision.v1`, fila `rdv2-<env>-followups-v1` e namespace `rdv2-<env>` com retenção de 72 h.
- **Autoridade humana** (ADR-0004 A4 e 0005 A4): só um usuário verificado, pelo cliente web registrado e com `followups:approve`, decide. Não existe ferramenta nem escopo MCP de aprovação. A autoridade original nunca é ampliada por permissões posteriores, e a leitura delegada respeita o escopo de registro gravado.
- **Prazos no relógio do banco:** a janela de aprovação é publicação + 300 s, e a preparação tem prazo fixo de 90 s. Os orçamentos são de 3 chamadas de modelo, 3 de ferramenta e 6 passos.
- **Rede:** as redes `workflow` e `workflow-db` são internas. API e web não estão em nenhuma das duas, e nenhuma porta é publicada.
- **Inventário real de bancos por ambiente:** banco da aplicação, mais `temporal` e `temporal_visibility` em um PostgreSQL próprio do engine. A consolidação em nuvem está diferida (ADR-0006 A2, ADR-0013 A2).
- **ADRs:** 0004 A4, 0005 A4, 0006 A2, 0008 A2, 0010 A2, 0011 A2 e 0013 A2. Nenhuma ADR nova.
- **Fronteira P04/P05:** o P05 (visões de observabilidade e uso, T06) não foi iniciado. O P04 entrega só a base: transições persistidas, `diagnose` e spans sem dados sensíveis.

## 4. Aceitação A01–A24

Evidência em `artifacts/evidence/v0.1.0/RDV2-WS-P04/`. O asterisco (`*`) vale para `local-p03-verify` e `local-p04-verify`. O procedimento `ops/evidence/p04-evidence.sh` terminou 16/16 com exit 0 nos dois ambientes.

| ID | Estado | Comando / evidência |
| --- | --- | --- |
| A01 | verified | `repository/01-baseline-and-branch.log`, `repository/05-runtime-images.log`, ADRs, versions.lock |
| A02 | verified | `make check-contracts` (`repository/03-…`), `TestRealClientFollowupJourney`, perfil MCP do P03 inalterado |
| A03 | verified | integração `TestRequestAtomicityAndIdempotency`; replay MCP → mesma execução, um comando de start |
| A04 | verified | integração `TestOutboxLeaseFencingAndBudget`; `*/13-diagnose.log` |
| A05 | verified | `TestStartDeliveryIdentityAndDeduplication`; `make test-workflows` → `TestWorkflowRedeliveryAfterCompletion` |
| A06 | verified | `TestWorkflowRedeliveryAfterCompletion`; teste unitário "terminal no PostgreSQL sem novo start mesmo sem histórico" |
| A07 | verified | `TestPreparationProposalAndBudgets`; `TestWorkflowApprovalWaitRestart` |
| A08 | verified | token MCP decidindo → 401; `TestDecisionAuthorityAtomicityAndConflicts`; e2e do viewer |
| A09 | verified | `TestDecisionAuthorityAtomicityAndConflicts`, `TestDecisionBindingIsPerExecution` |
| A10 | verified | `TestDeadlineArbitration`; `TestNoDecisionExpiresAtTheDatabaseDeadline` |
| A11 | verified | e2e de aprovação; MCP request → aprovação web → um follow-up |
| A12 | verified | e2e de rejeição; expiração **real** de 300 s (`TestWorkflowZRealExpiry`), sem relógio acelerado; os testes acelerados estão identificados à parte |
| A13 | verified | worker morto em `awaiting_approval`, substituto conclui a mesma execução uma vez |
| A14 | verified | reinício do worker **e do engine** com due time futuro; efeito no horário original |
| A15 | verified | queda do banco além das tentativas; `make reconcile-execution` duas vezes (`recorded_workflow_finalization_failed`, depois `none`) |
| A16 | verified | `TestEffectUniquenessAndCurrentAuthority`, `TestDelegatedReadCannotWidenRecordScope`, negativas do P03 |
| A17 | verified | `TestPreparationProposalAndBudgets` (reserva antes da chamada, sem reembolso, 3/3/6) |
| A18 | verified | replay de histórico real com o código final; `TestReplayRecordedHistory` |
| A19 | verified (local) | `TestWorkflowIsolation` em `local-p04-verify` contra o peer `local-p03-verify`: tudo recusado, com controle positivo |
| A20 | verified | cliente MCP real com PKCE nas 3 ferramentas; e2e de resposta perdida, duplo clique e troca de tenant |
| A21 | verified | 9 sentinelas, 0 encontradas no histórico decodificado, logs e traces; `*/15-redaction.log` com 0 |
| A22 | verified | upgrade do P03 reconstruído só com linhas aditivas; ambiente novo; regressões P01–P03; `down` preserva dados e histórico |
| A23 | verified | run hospedado 47693635922; self-test do procedimento; `go test -race` |
| A24 | verified | índice, status, ADRs, CHANGELOG, este relatório e o inventário de limpeza |

## 5. Achados, causas, correções e limitações

**Achados corrigidos:**

- **F02 (resíduo do P03).** Spans da web levavam query string em `http.target`. Reproduzi com o marcador sintético `/?rdv2marker=P04F02SENTINEL`. O exportador da web agora remove query e fragmento, e o scan encontra 0.
- **Revisão independente.** Encontrou quatro problemas, todos corrigidos antes das evidências:
  - Uma tentativa por claim, e comando esgotado vai para `dead` sem envio.
  - O caminho `dead` segura a linha com fencing.
  - A leitura delegada não amplia o escopo de registro.
  - Decisão presa à própria execução por FK composta.
- **Defeitos de desenvolvimento:**
  - Faltava o arquivo de dynamic config do engine.
  - A web recalculava `dueAt` no reenvio e recebia 409.
  - O replay precisava do ID original do workflow.

**Avisos:**

- **Tentativa 1 do upgrade.** Editei o script de evidência enquanto ele rodava, e a execução quebrou. Foi defeito do harness, não do produto. Os passos 00–08 já tinham passado, inclusive a comparação de upgrade. Guardei tudo em `local-p03-verify/upgrade-attempt-1/` e rodei o procedimento completo de novo.
- **Regressão de queda do Keycloak do P03.** A primeira versão do procedimento não ativava `RDV2_MCP_OUTAGE=1`, então `TestIdentityOutage` foi pulado nas duas execuções. Rodei à parte em `local-p04-verify` com a mesma release: 12/12 (`16-mcp-identity-outage.log`). O `5c31676` corrige o procedimento.
- **Upgrade a partir de base reconstruída.** O volume original do P03 não sobreviveu ao container novo. A base foi **reconstruída** a partir de `cfe26c7` e está rotulada assim (`local-p03-verify/p03-reconstruction/`). Não é o volume original.

**Limitações:**

- O gRPC do engine é texto puro na rede interna do Compose. TLS/mTLS fica para a nuvem (P07/P08).
- Só modelo `mock`. Nenhuma alegação de IA real, custo real ou GCP.
- Não há KEDA nem escala a zero.
- A suíte de integração não roda com `-race`, porque o container de teste não tem gcc. Os testes unitários rodaram com `-race` e passaram.
- A migração `00003` aplicada no `local-dev` é anterior às FKs compostas. Isso afeta só o ambiente de desenvolvimento; os dois ambientes de evidência aplicaram a versão final.
- Depois da tentativa 1, mudaram o comentário de ADR no código e a concorrência do worker (1 atividade, 2 tarefas de workflow). As duas execuções completas já usam o código final.
- Sobra um ponto herdado: `router.go:80` registra `err.Error()` num caminho inesperado. Não mudei isso no P04.

## 6. Como demonstrar

Pré-requisitos: container ou máquina com Docker, `make bootstrap ENV=<id>` e `make trust`. O modelo é **`mock` determinístico**, e o efeito é **interno** (só um registro).

```bash
make build
make up ENV=local-p04-verify
make seed ENV=local-p04-verify SEED_FOREIGN=1
make smoke ENV=local-p04-verify
# navegador: https://localhost:8443  → entrar como tenant-a-operator → pedir follow-up → aprovar
make test-mcp ENV=local-p04-verify          # cliente MCP real (PKCE) + jornada followups_request/executions_get
make test-workflows ENV=local-p04-verify    # restart de worker/engine, queda do banco, expiração real de 300 s, replay
make reconcile-execution ENV=local-p04-verify EXECUTION_ID=<uuid>
ENV=local-p04-verify ./ops/rdv2.sh compose run --rm --no-deps worker diagnose
ops/evidence/p04-evidence.sh local-p04-verify             # procedimento completo (RDV2_PEER_PROJECT=<projeto> para a sonda A/B)
```

Inspeção: `GET /api/v1/executions/{id}` mostra estado, proposta e `allowedActions`. O perfil `tools` (`temporal-cli`) permite `workflow show` dentro da rede interna.

## 7. Processos e recursos no momento da entrega

Tudo abaixo está neste container de agente, que é efêmero. Não há nada no seu computador nem na nuvem.

- **Em execução:**
  - Projeto Compose `rdv2-local-p04-verify` completo (entry em `127.0.0.1:8443`, Keycloak, API, web, PostgreSQL, collector, Temporal, banco do engine, worker, dispatcher).
  - Do `rdv2-local-p03-verify`, só PostgreSQL, banco do engine e Temporal, como peer da sonda de isolamento.
- **Volumes:**

  | Ambiente | `pgdata` | `temporaldata` |
  | --- | --- | --- |
  | `local-dev` | 83 MB | 78 MB |
  | `local-p03-verify` | 82 MB | 78 MB |
  | `local-p04-verify` | 82 MB | 78 MB |

- **Redes:** `rdv2-local-p03-verify_{default,workflow,workflow-db}` e `rdv2-local-p04-verify_{default,workflow,workflow-db}`.
- **Imagens:**
  - Release final `local-835e7541e365` (api, web, entry, worker).
  - Baseline P03 reconstruída `local-77294a04a288`.
  - Releases intermediárias de desenvolvimento: `local-8ea507e66d48`, `local-5af67295af5e`, `local-78c21d2c8c1e`, `local-0e3e30a2e4ca`, `local-c9a8d3a122c8` e entry dessas mesmas.
  - Upstream fixadas: Temporal server, admin-tools e PostgreSQL.
- **Worktrees:**
  - `/home/user/rdv2-lab` (branch P04)
  - `/tmp/p04-helper` (branch auxiliar `996b7c6`)
  - `/tmp/p04-p03base` (`cfe26c7`, reconstrução do P03)
- **Branches remotas novas:** `feat/rdv2-ws-p04-durable-journey` e `ci/rdv2-ws-p04-durable-journey-source-check`.

## 8. Candidatos à limpeza (só com sua aprovação)

| Caminho / recurso | Finalidade | Tamanho aprox. |
| --- | --- | --- |
| worktree `/tmp/p04-p03base` | reconstrução da base P03 em `cfe26c7` | 631 MB |
| worktree `/tmp/p04-helper` | branch auxiliar do check hospedado | 26 MB |
| `/tmp/p04ev` | logs de rascunho (os sanitizados já estão na evidência) | 340 KB |
| `tests/e2e/test-results` | saída do Playwright | 8 KB |
| imagens das releases intermediárias (5 conjuntos acima) | builds de desenvolvimento | ~2,6 GB recuperáveis segundo `docker system df` (camadas compartilhadas) |
| volumes `rdv2-local-p03-verify_*` | base reconstruída + upgrade | 160 MB |

Preservar, a menos que você peça outra coisa:

- as branches
- `local-dev_*` e `local-p04-verify_*`
- a release final e a imagem da base P03
- toda a evidência e o código

Regra aplicada: nenhuma limpeza destrutiva (`git clean`, `reset --hard`, remoção de worktree, volume ou imagem) sem aprovação explícita.

## 9. Próxima ação

1. Revisar o PR do P04 e decidir a integração: fast-forward de `main` até o head verificado do PR, conforme ADR-0014 A2. Requer um "sim" seu.
2. Depois, decidir a limpeza da seção 8.
3. Mais tarde, refinar o P05. Ele não foi iniciado, e nada de nuvem nem release foi feito.
