# RELATÓRIO — RDV2-WS-P04-CORRECTIONS (correções da revisão do PR #6)

Data: 2026-12-06 (-03:00). Escopo: somente local (Docker Compose), modelo determinístico `mock`, sem inferência real, sem GCP, sem mensagens externas. Repositório privado <https://github.com/guiofsaints/rdv2-lab>, branch `feat/rdv2-ws-p04-durable-journey`, [PR #6](https://github.com/guiofsaints/rdv2-lab/pull/6).

## 1. Resultado

As seis falhas da revisão (F01–F06) foram reproduzidas antes da correção, corrigidas e provadas no código-fonte final `cda0c0e`. Os gates P04-C01..C12 têm evidência; o `make check` completo passou nesse SHA exato no GitHub Actions; o procedimento de evidência passou 16/16 em `local-dev` (armazenamento retido real, com o esquema antigo reparado pela migração `00004`) e em `local-p04-verify`. Duas revisões independentes foram feitas e todos os achados dentro do escopo foram corrigidos. Depois da sua revisão de `53b4cf9`, o achado H01 (consulta de volumes interpretada sem checar o exit code) foi corrigido em `d07e17f`, com self-test e `make check` completo nessa fonte (§12).

Com isso, o P04 volta a `verified` no escopo local. Na entrega das correções, nada tinha sido integrado em `main`. **Atualização 2026-12-07:** com a sua autorização, o PR #6 foi integrado por fast-forward de `main` para `13a66e3` (§13); a limpeza continua dependendo de uma decisão sua.

## 2. SHAs

| Papel | SHA |
| --- | --- |
| Base (`main`, merge-base) | `cfe26c737be7ecb099e7f27b58cddfbe873bfe25` |
| Cabeça revisada do PR #6 (linha de base desta correção) | `542af6c` |
| Implementação (último commit de código/docs) | `cda0c0e257d77c53575bccaf98c7ae0db77c2d41` |
| Testado em runtime | `cda0c0e`, build limpo, release `local-cdcb8777f0ce` (digest de conteúdo `sha256:cdcb8777f0ce…a3cb`) |
| `make check` completo hospedado | `cda0c0e`, [run 47714043419](https://github.com/guiofsaints/rdv2-lab/actions/runs/47714043419); fonte final `d07e17f`, [run 47734355255](https://github.com/guiofsaints/rdv2-lab/actions/runs/47734355255) |
| Evidência, status e relatório (primeira entrega) | `53b4cf9` |
| Correção H01 (revisão do dono em `53b4cf9`) | `d07e17ff45668439375eb89f9e6913c4bf00c00b` (fonte final checada) |
| Final (evidência, status e este relatório) | `13a66e3` (cabeça do PR #6, publicada sem push forçado e integrada em `main` em 2026-12-07, §13) |

Commits da correção (todos com `Refs: RDV2-WS-P04`, porque o commitlint aceita apenas a forma `RDV2-WS-Pnn`; o corpo de cada um explica o item RDV2-WS-P04-CORRECTIONS): `bc4ca9c` (status reaberto), `95a9395`, `f911ff8`, `24511fb`, `fd6ed6c`, `9d4d154`, `ee10a72`, correções da revisão `04d8889`, `381d608`, `f8c3929`, `7807892`, `0eaa0f2`, `85cd47c`, `b29d2d5`, `cda0c0e`. Nada foi reescrito depois de publicado; nenhum push forçado. O commit `3c309e0` nunca foi publicado: o hook de pre-push exigiu uma entrada no CHANGELOG e ele foi emendado para `cda0c0e` antes do primeiro push.

## 3. Achados F01–F06

| Achado | Reprodução antes da correção | Correção | Prova |
| --- | --- | --- | --- |
| F01 reconcile/diagnose tratavam run ativo como fechável | `findings/F01-F02-reproduction-before-fix.log`: diagnose recomendava `reconcile` para um run `RUNNING` | Status tipado do Temporal (`enumspb`): só COMPLETED/FAILED/CANCELED/TERMINATED/TIMED_OUT são reconciliados; RUNNING → `active_run`; qualquer outro aberto (p. ex. pausado) → `unexpected_status`; terminal preservado; diagnose recomenda `reconcile` exatamente quando o reconcile agiria (`95a9395`, `04d8889`) | unitário `recovery_test.go`; runtime `TestWorkflowCReconcileRefusesActiveRuns`, `TestWorkflowDatabaseOutageReconcile` |
| F02 start aceito ficava sem run vinculado | mesmo log: start `delivered` com `workflow_run_id` NULL | O dispatcher grava o run aceito antes do ACK (novo ou AlreadyStarted verificado por tipo, fila e hash); nunca sobrescreve; start morto já aceito vira `delivered`; descoberta pelo describe do workflow ID (consistente), lista só como guarda de ambiguidade (`95a9395`, `04d8889`) | unitário `deliverer_test.go`; integração `TestOutboxDeadHandlerSettlesAcceptedCommand`; runtime `TestWorkflowCUnboundStartAfterOutage`, C09 |
| F03 navegador não abria execução existente | `findings/F03-F04-F05-web-reproduction-before-fix.log` | Campo "abrir por ID" (UUID validado, tenant atual, 403/404 sem dados) (`24511fb`) | navegador `TestMCPRequestApprovedInBrowser` (`open-execution.spec.ts` 2/2) |
| F04 reenvio após o primeiro 202 perdia a observação | mesmo log | Reenvio mantém a mesma execução e continua observando até o resultado; resposta tardia de decisão descartada (`24511fb`, `381d608`) | e2e "a resend after the first 202 keeps observing through approval" |
| F05 troca só do contato dava `409 idempotency_conflict` | mesmo log | Nova intenção (requestId e dueAt novos) quando contato, instrução ou minutos mudam; reenvio igual mantém a identidade (`24511fb`) | e2e "changing only the contact sends a new request key" |
| F06 reconcile não achava a execução (busca por posição em lista) | `findings/F06-reconcile-unbound-before-fix.log`: `not_open`/`none` para `0cf1a036…` | Busca por ID exato dentro do ambiente; reparo da execução legada sem run; diagnóstico limitado a 200 com `truncated`; linha `journey` no `make status` (`95a9395`) | integração `TestRecoveryLookupIsExactAndScoped`; runtime `TestWorkflowCLegacyUnboundRepair` |

## 4. Gates

Tipo de prova: U = unitário, I = integração (PostgreSQL real), R = runtime real (ambiente Compose completo, Temporal real), B = navegador real (Playwright/Chrome).

| Gate | Status | Prova |
| --- | --- | --- |
| P04-C01 linha de base, propriedade, falhas reproduzidas, status | verified | `repository/01-baseline-and-commits.log`, `findings/`, `*/00-identity.log`, `*/05-workflow-boundary.log` |
| P04-C02 ativos/inverificáveis recusados; fechado reconciliado | verified | U + R (§3) |
| P04-C03 binding exato recuperável em falha de banco/ACK | verified | U + I + R (C04 com banco fora após a entrega; C09) |
| P04-C04 execução legada (entregue + run NULL) reparada de forma idempotente | verified | R: execução legada real `0cf1a036…` (produzida pela implementação anterior, `local-p04-verify-focused/`) e fixture controlada rotulada nos dois runs completos |
| P04-C05 busca exata por ambiente, terminal preservado, diagnóstico limitado | verified | I + U + R (`*/06-status.log`, `*/13-diagnose.log`) |
| P04-C06 execução criada via MCP aberta e decidida no navegador; reload/relogin; ID de outro tenant | verified | B + R |
| P04-C07 reenvio após o 202 mantém a observação até o resultado | verified | B |
| P04-C08 troca só do contato cria comando distinto; reenvio igual estável | verified | B + I |
| P04-C09 crash real do dispatcher após start aceito e antes do ACK | verified | R (§5) |
| P04-C10 crash real do worker após o commit do efeito e antes do ACK da activity | verified | R (§5) |
| P04-C11 reparo aditivo em esquema antigo, final e novo | verified | I + R (§6) |
| P04-C12 harness detecta os falsos sucessos; checagens completas no SHA; relatório | verified | self-test 21 casos, checagem de árvore limpa e congelamento nos dois runs, `make check` hospedado, revisão independente, este relatório; reaberto pela H01 e fechado de novo em `d07e17f` (§12) |

Gates A01–A24 afetados: A03, A05, A06, A08, A09, A11, A15, A19, A20, A22, A23 e A24 ganharam a evidência corretiva acima, além da evidência do primeiro run; os demais mantêm a evidência original e foram reexecutados nos dois runs completos (`docs/execution/evidence-index.md`).

## 5. Interrupções reais A05/A15

A barreira de teste (`RDV2_TEST_BARRIER="<ponto>:<execution-id>"`) só é honrada por registros de ambiente local, fica inativa em execução normal e não é alcançável por HTTP/MCP. O teste sobe um contêiner avulso do mesmo serviço com a variável, espera a linha de log `"msg":"test barrier reached"` do próprio processo e o mata com SIGKILL.

- **A05 (C09, `local-dev`):** ponto `dispatcher.start.accepted`, execução `669d86b7…`. O worker ficou pausado para que só o dispatcher substituto pudesse vincular o run. Na barreira: run `01a24da3-7ab8…` aceito no Temporal, comando `inflight:1`, binding vazio; contêiner `571e8c1d59ce` morto. O substituto recuperou o comando após o lease, recebeu AlreadyStarted, verificou e vinculou o mesmo run antes do ACK (`delivered:2`). Depois: um run, uma aprovação, um efeito, `succeeded`. O mesmo cenário passou em `local-p04-verify`: execução `3a5de4b3…`, run `01a24db2-c641…`, contêiner `ac9e1cd60e0c`, binding vazio e `inflight:1` na barreira, `delivered:2` com o mesmo run depois.
- **A15 (C10, `local-dev`):** ponto `worker.effect.committed`, execução `f2fbab35…`. Na barreira: follow-up `af2ad980…`, evento de sucesso e auditoria commitados, run ainda `RUNNING`; contêiner `10cc4d117098` morto. O worker substituto repetiu a activity e recebeu o mesmo follow-up; um efeito, um evento de sucesso, orçamentos inalterados, run `COMPLETED`. O mesmo cenário passou em `local-p04-verify`: execução `199947cc…`, contêiner `2dab482f5567`, mesmo follow-up `2341a958…` após o retry.

## 6. Reparo de esquema (`00004`)

- **Ambiente retido real (`local-dev`):** o volume `rdv2-local-dev_pgdata` tinha aplicado um rascunho anterior da `00003` (FKs de decisão de uma coluna). A tentativa 1 aplicou a `00004` nesse volume real: antes `migrations 1,2,3` e as FKs antigas; depois somente as três restrições documentadas (`decisions_execution_id_decision_id_key`, `commands_…_fkey`, `followups_…_fkey`, todas validadas) e a migração 4 (`local-dev-attempt1/04-upgrade-comparison.log`). Nenhum volume foi recriado e a `00003` aplicada não foi editada. O veredito dessa tentativa falhou por dois motivos fora do produto, e ela foi mantida como registro: o shell que rodou o procedimento não tinha o Node 24 no `PATH` (passo 11) e o passo de down/up encontrou um literal SQL perdido no harness, falhando de forma fechada (corrigido em `cda0c0e`). A tentativa 2 (`local-dev/`, 16/16) usou o snapshot anterior ao reparo como baseline, então a comparação antigo → final está dentro de um run aprovado.
- **Fixture reconstruída:** os testes de integração usam `tests/integration/testdata/earlier-00003/` (cópia do rascunho da `00003` em `59efe76`) para criar o esquema antigo em bancos descartáveis. É uma reconstrução, não o volume retido: prova a atualização no local, a recusa sem mudanças quando há linhas cruzadas entre execuções (erro `23503`), o no-op nos esquemas final e novo e a checagem das definições efetivas.
- **Esquema final (`local-p04-verify`):** a `00004` não muda nada; a comparação com o snapshot do primeiro run mostra só a migração 4.

## 7. Comandos

- Abrir/retomar no navegador: `https://localhost:8443`, entrar como operador, colar o ID no campo "Open execution" (aceita a execução de qualquer cliente, inclusive MCP, se o tenant atual tiver acesso).
- Inspecionar: `make status ENV=<id>` (linha `journey`: backlog do outbox, achados, execuções que pedem reconcile) e `./ops/rdv2.sh compose run --rm --no-deps -T worker diagnose` (JSON completo, até 200, `truncated` informado; logs vão para stderr).
- Reconciliar: `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` → `terminal_unchanged`, `recorded_workflow_finalization_failed` (uma vez) ou recusa sem mudança (`absent`, `start_queued`, `active_run`, `unexpected_status`, `unverifiable`).
- Evidência: `RDV2_EVIDENCE_ROOT=artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections ops/evidence/p04-evidence.sh <env> [--self-test]` (exige árvore commitada; `RDV2_P04_BASELINE_SNAPSHOT`, `RDV2_PEER_PROJECT` opcionais).

## 8. Checagem completa e revisão independente

- `make check` completo em `cda0c0e`: run 47714043419, job 146286056994, Ubuntu 24.04, Go 1.26.11, Node 24.23.0, pnpm 10.34.9, `make_check_exit=0`, `0 issues.` duas vezes, `No vulnerabilities found.`, CHANGELOG presente para `cfe26c7..cda0c0e`. Helper novo `ci/rdv2-ws-p04-corrections-source-check` (commit `34c616a`, não faz parte do código checado). Observações anteriores no mesmo helper: `b29d2d5` passou (run 47713116356); o run 47713925216 falhou no checkout porque apontava para `3c309e0`, nunca publicado. Log em `repository/external-check/`.
- Local: `govulncheck` não alcança vuln.go.dev daqui (bloqueio de egress do sandbox); por isso a checagem hospedada. `go test -race` em `cda0c0e`: `repository/04-go-test-race.log`. O lint com tags do `make check` não inclui a tag `workflows`; rodei o golangci-lint fixado com ela manualmente: `0 issues.` (não alterei o `make check`).
- Revisão independente, passo 1 (12 achados) e passo 2 (1 alto: o teste de outage ainda esperava o formato antigo do reconcile; 4 baixos no harness). Todos corrigidos. Uma decisão deliberada, documentada no ADR-0006 A3: um start morto continua sem limite de tentativas enquanto o Temporal estiver inacessível, porque gravar uma falha que o motor pode contradizer seria pior que esperar; a linha aberta aparece como `outboxOpen` no diagnose e no `make status`.

## 9. Limitações

- A garantia de "nunca sobrescrever o binding" está no adaptador (só grava com run NULL, sob lock de linha) e no teste unitário; não há caso de integração dedicado.
- A execução legada real foi reparada no run focado; os runs completos usam uma fixture controlada e rotulada, porque não resta execução legada.
- gRPC do motor em texto puro na rede interna do Compose; somente `mock`; sem KEDA; integração sem `-race` no contêiner de teste; isolamento A19 no escopo local do Compose.

## 10. Inventário de recursos e candidatos à limpeza (nada foi removido)

| Recurso | Uso | Situação |
| --- | --- | --- |
| Compose `rdv2-local-p04-verify` | ambiente verificado, em execução em `127.0.0.1:8443` | manter |
| Compose `rdv2-local-dev` (só PostgreSQL, banco do motor e motor) | par de isolamento | pode ser parado com `make down ENV=local-dev` |
| Volumes `rdv2-local-dev_*`, `rdv2-local-p04-verify_*` | dados retidos | manter |
| Volumes `rdv2-local-p03-verify_*` | baseline P03 reconstruído do P04 | candidato |
| Worktree `/tmp/p04c-helper` (27 MB, branch `ci/rdv2-ws-p04-corrections-source-check`) | helper desta checagem | candidato (branch mantida) |
| Worktree `/tmp/p04-helper` (631 MB) e `/tmp/p04-p03base` (26 MB) | helper e reconstrução P03 do primeiro P04 | candidatos |
| `/tmp/p04ev` (~0,5 MB) | logs de build e rascunhos | candidato |
| Imagens `rdv2-*` de releases intermediárias (`local-fad504aa0671`, `local-685fcba45aa5`, `local-de89090ff3ee`, `local-ba3a8666422e`, `local-32bfd7aa22a7` e anteriores) | builds de desenvolvimento | candidatas; manter `local-cdcb8777f0ce` (testada) e `local-835e7541e365` (primeiro run) |
| `tests/e2e/test-results/` | saída do Playwright (ignorada pelo Git) | candidato |

## 11. Próxima ação

1. Integração do PR #6 em `main`: concluída em 2026-12-07, com a sua autorização (§13).
2. Limpeza da tabela acima: continua pendente, como decisão separada sua, item por item. Nada foi removido.
3. P05 não foi iniciado.

## 12. Achado H01 (sua revisão de `53b4cf9`)

- **Problema:** em `ops/evidence/p04-evidence.sh`, o `pre_snapshot` interpretava a saída vazia de `docker volume ls` como ambiente novo sem verificar o exit code. Uma consulta com erro (por exemplo, daemon do Docker inacessível) registraria o armazenamento como `absent` e pularia a comparação do armazenamento retido.
- **Correção (`d07e17f`):** a saída e o exit code são capturados antes da interpretação. Consulta com erro faz o passo falhar e grava o estado `unknown`, que a comparação posterior também rejeita; só uma consulta bem-sucedida sem volume é `absent`/ambiente novo. O guia (`local-foundation.md`) e o CHANGELOG foram ajustados.
- **Self-tests novos:** consulta de volumes com erro (falha, `unknown`, sem mensagem de ambiente novo); consulta bem-sucedida sem volume (passa, `absent`); volume existente com falha no snapshot (falha, `retained`); volume existente com snapshot bem-sucedido (passa); estado `unknown` rejeitado na comparação. Controle negativo: o mesmo self-test contra uma cópia com a lógica antiga falha (`repository/05-evidence-self-test-d07e17f.log`).
- **Checagens na nova fonte:** self-test completo OK em `d07e17f`; `make check` completo hospedado em `d07e17f` ([run 47734355255](https://github.com/guiofsaints/rdv2-lab/actions/runs/47734355255), job 146350797375, helper `2662644`): `make_check_exit=0`, `0 issues.` duas vezes, `No vulnerabilities found.`, CHANGELOG presente para `cfe26c7..d07e17f`.
- **Evidência preservada:** entre `cda0c0e` e `d07e17f` não mudou código de produto, migração, web ou workflow (`repository/06-h01-source.log`). Por isso, conforme sua instrução, Temporal, web e migração não foram repetidos; os runs 16/16 de `cda0c0e` continuam válidos para o produto.
- Merge, limpeza e P05 continuam pendentes.

## 13. Integração (2026-12-07)

Autorização: sua mensagem de 2026-12-07 02:27 (-03:00).

- **Preflight:** `origin/main` = `cfe26c7`, ancestral da cabeça revisada `13a66e3`, sem merge commits; PR #6 aberto e sem conflitos; checagens da cabeça verdes ([run 47735255279](https://github.com/guiofsaints/rdv2-lab/actions/runs/47735255279), push; [run 47735260163](https://github.com/guiofsaints/rdv2-lab/actions/runs/47735260163), pull_request); `make check` completo em `d07e17f` ([run 47734355255](https://github.com/guiofsaints/rdv2-lab/actions/runs/47734355255)); `d07e17f..13a66e3` só altera `docs/` e `artifacts/`; `make check` local em `13a66e3` passou em tudo, exceto `govulncheck` (vuln.go.dev bloqueado no sandbox; as entradas Go são idênticas às de `d07e17f`).
- **Integração:** `git push origin 13a66e36f93ce8fae4d9f8a235e6056acb41a030:refs/heads/main`, push normal com hooks ativos, sem force e sem refspec `+`. `main` passou de `cfe26c7` para `13a66e3`; o GitHub marcou o PR #6 como merged às 02:37:00 (-03:00), com `merge_commit_sha` = `13a66e3`.
- **Checagem pós-integração:** run de push em `main` [47757615871](https://github.com/guiofsaints/rdv2-lab/actions/runs/47757615871) (job 146424461524): sucesso.
- **Identidade das fontes:** a evidência de runtime é de `cda0c0e`; `d07e17f` alterou só o harness de evidência; `d07e17f..13a66e3` é só documentação e evidência. Temporal, web e migração não foram reexecutados nas fontes posteriores.
- **Ocorrência:** o contêiner do agente reiniciou durante o preflight. O daemon do Docker foi reiniciado; `rdv2-local-p04-verify` e o par de isolamento de `rdv2-local-dev` voltaram sem rebuild. A primeira tentativa do `make check` local, feita com o Docker parado, foi guardada.
- **Proteção:** `main.protected=false` e rulesets indisponíveis no plano atual (403). A imposição no servidor continua `deferred`; a conferência foi feita pelas checagens na cabeça do PR e no push em `main`.
- **Registro administrativo:** esta seção entra em `main` por um PR só de documentação (branch `docs/rdv2-ws-p04-integration-record`); o SHA desse commit está na mensagem de entrega, não neste arquivo.
- **Evidência:** `../integration/01-preflight-and-integration.log`, `../integration/02-make-check-local-13a66e3.log` e `../integration/02a-make-check-local-13a66e3-docker-not-running.log`.
- **Pendentes:** limpeza (decisão separada; inventário do §10 inalterado) e P05 (não iniciado). O P04 está verificado localmente, apenas com o modelo determinístico `mock`; continuam as limitações do §9 (gRPC interno do motor sem TLS, sem KEDA, integração sem `-race`).
