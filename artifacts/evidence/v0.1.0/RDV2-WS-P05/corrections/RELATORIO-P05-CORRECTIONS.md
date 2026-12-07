# Relatório RDV2-WS-P05-CORRECTIONS (pt-BR)

Prompt: `prompts/RDV2-WS-P05-CORRECTIONS.md`, revisão 1.0. Data: 2026-12-07. Horários em -03:00, salvo indicação. Executor: agente Claude (Opus 5.5).

Escopo da evidência:

- O modelo do runtime é `mock` determinístico.
- Os casos F01/F02 usam um transporte local controlado, que conta as requisições no servidor.
- Nenhum pedido chegou a um provedor de modelo.
- Vertex real não foi executado e o GCP não foi criado.
- Nenhuma release, tag ou imagem foi publicada.

Caminhos relativos a `artifacts/evidence/v0.1.0/RDV2-WS-P05/corrections/`.

## 1. Resultado

**F01–F04 estão resolvidas e as portas P05-C01..C10 passaram com evidência.** O P05 volta a `verified` no escopo local.

A integração do P05 continua a mesma (PR #8, `main` `2428e3a`). As correções estão no [PR #10](https://github.com/guiofsaints/rdv2-lab/pull/10), empilhado sobre o registro do [PR #9](https://github.com/guiofsaints/rdv2-lab/pull/9), e aguardam a sua revisão e decisão de integração.

| Constatação | Portas originais | Portas de correção | Disposição |
| --- | --- | --- | --- |
| F01: dono obsoleto parado depois da autorização final e antes do transporte | A10 | C03, C07 | Defeito real, reproduzido em vermelho e corrigido. O permit agora fica preso ao processo que confirmou o envio. |
| F02: processos de SO independentes até o `dueAt` | A09 | C04 | Faltava prova. O teste novo passa; a correção de F01 também vale para ele. |
| F03: evidência de observabilidade podia passar sem evidência | A23, A25 | C05, C06 | Corrigido nos leitores dos testes e, depois, no procedimento de evidência (achado novo, §3). |
| F04: procedimento de recuperação do permit inutilizável | §6, A09, A10, A26 | C07 | Procedimento estreito implementado, documentado e exercitado: fixtures determinísticos, mais o wrapper real para leitura e recusas. |

Três rodadas com fonte congelada (`ops/evidence/p05-evidence.sh`) terminaram 19/19 com exit 0:

| Rodada | Fonte | Release | Ambiente | Armazenamento |
| --- | --- | --- | --- | --- |
| 1 | `320b422` | `local-f618ed34eadb` | `local-p05c-fresh2` | vazio (migrações 1..7 aplicadas) |
| 2 | `320b422` | `local-f618ed34eadb` | `local-dev` | retido, upgrade 5 → 7 aditivo |
| 3 | `6de8264` (fonte final) | `local-2a1e3d1c7071` | `local-dev` | retido; leu o export de traces da rodada inteira: 5,2 MB e 0 achados |

O `make check` completo hospedado passou na fonte final `6de8264`: run 47924540859, exit 0, `No vulnerabilities found.`

## 2. Identidades

| Item | Valor |
| --- | --- |
| Base | `main` `2428e3afd48b4542a5b192de69ae82d5b5bf4ed7` (P05 integrado pelo PR #8) |
| PR #9 (registro administrativo, C02) | aberto, head `a40a624daf1013b038c6b55349fc690a2abf98bc`, branch `docs/rdv2-ws-p05-integration-record` |
| Branch das correções | `fix/rdv2-ws-p05-review-corrections`, empilhado sobre `a40a624`; [PR #10](https://github.com/guiofsaints/rdv2-lab/pull/10), atribuído a você |
| Commits de produto, teste e procedimento | `74db2e2` (leitores F03), `06d0d19` (prompt), `00dafb2` (regressão vermelha F01), `d0122e7` (identidade de despacho e cerca, migração `00006`), `67281af` (busca truncada no Tempo falha), `a312996` (revisão: guardas `00007`, instante de observação), `bcb0cde` (controles antes da varredura), `7859293` (runbook, ADRs), `da01317` (mensagem de recusa), `182fcf9` (`TestDispatchGuards` no `make test-maestro`), `d6bbdc1` (versão de schema no smoke), `f6af80b` (segundo ambiente novo), `320b422` (modelos gerados), `8542cf1` (export de traces anexado e checagens que falham), `6de8264` (nota no guia) |
| Fonte final testada | `6de8264f75385d2e88f7115338f4ee237ea738df` (release `local-2a1e3d1c7071`). `320b422..6de8264` muda só a configuração de export em arquivo do Collector, o procedimento de evidência, o CHANGELOG e uma linha do guia; não mexe em Go, web nem migrações. |
| `make check` completo | `6de8264`: [run 47924540859](https://github.com/guiofsaints/rdv2-lab/actions/runs/47924540859), job 146996221860, helper `6cecdd6`. `320b422`: [run 47911495096](https://github.com/guiofsaints/rdv2-lab/actions/runs/47911495096), helper `fe6871d`. Ambos: `0 issues.` duas vezes, `No vulnerabilities found.`, `check: OK`, `make_check_exit=0` (`c09/03-…`, `c09/04-…`). |
| Commits posteriores | só evidência, status e relatório (ver o PR #10) |
| Hooks | instalados neste clone e idênticos às fontes do repositório (`c01/`). Todos os pushes rodaram os hooks: sem `--no-verify` e sem force. |

O helper `ci/rdv2-ws-p05-corrections-source-check` é só um workflow descartável de verificação; não é fonte do produto. Outras rodadas dele:

- 47905882867 (`7859293`) e 47906868203 (`da01317`): canceladas, porque a fonte mudou.
- 47908071519 (`182fcf9`): **falhou** só no passo de saídas geradas (`c09/02-…`).

## 3. O que estava errado e o que mudou

### F01 (A10): o permit era liberado com o dono ainda vivo

**Reprodução**, antes da correção (produto `a40a624`, teste `00dafb2`, `f01/01-red-stale-owner-before-fix.log`):

- O dono A estava parado na barreira, depois da autorização final.
- A expiração do prazo levou a resolução `known_completion` a liberar o permit.
- **Uma requisição concorrente chegou ao servidor** enquanto A ainda podia enviar.

**Correção mínima** (`d0122e7`, `a312996`):

- A autorização final grava a identidade do processo que vai enviar (`host/pid/start-time`). Ela é gravada uma vez, com o relógio do banco e dentro do prazo da tentativa.
- Um permit `uncertain` não sai desse estado por expiração de prazo, reinício do banco, linha terminal ou geração maior. Ele só é liberado por uma resolução que prove a aposentadoria de cada processo que confirmou envio. Essa observação precisa ser posterior ao bloqueio.
- A migração `00007` acrescenta guardas no banco:
  - recusa identidade de despacho no INSERT;
  - carimba a confirmação com o relógio do banco;
  - recusa confirmação depois do prazo;
  - nunca libera um permit `held` enquanto um resultado de modelo é desconhecido.
- Tentativas reservadas antes de `00006`, ou por um worker antigo durante o upgrade, ficam `dispatch_untracked` e são recusadas pelo procedimento.

### F02 (A09): processos independentes

`TestClaimantProcessesThroughDueAt` roda dois processos claimant (o binário de teste reexecutado), com PIDs, pools e sessões de banco distintos, no caminho real de admissão e despacho. A sequência segue a ordem das atividades do `FollowupWorkflow@1`.

Antes não havia teste. Registro a ausência; não há um vermelho histórico a mostrar.

### F03 (A23/A25): evidência que pode falhar

**Correções nos testes** (`74db2e2`, `67281af`, `bcb0cde`):

- Os leitores de `tests/mcp/obsevidence` falham em erro de leitura, JSON inválido, envelope de erro e resposta sem dados. `TestPriorPatternFalsePass` mostra que o padrão antigo passava nesses casos (`f03/00-…`).
- Erros de escrita, de fechamento e de parse numérico propagam.
- Uma busca truncada no Tempo falha.
- Na redação, os controles positivos são lidos antes da varredura.
- Na queda do Collector, a ausência do trace não amostrado só conta depois que um controle amostrado aparece no Tempo e o lookup do não amostrado devolve 404 com corpo vazio.
- Nenhuma allowlist foi ampliada e nada é mascarado antes da varredura.

**Achado novo, da mesma classe, no procedimento de evidência** (`f03/03-run-export-false-pass.log`, corrigido em `8542cf1`):

- **Como apareceu:** a rodada retida em `320b422` passou com um aviso `jq: parse error` no passo 18.
- **Causa:** o exportador em arquivo do Collector trunca `traces.jsonl` a cada start (`append` vem `false` por padrão). O passo 18 lê o export a partir do offset gravado no início da rodada.
- **Efeito na rodada nova** (`local-p05c-fresh2`): a varredura só via os spans posteriores ao último restart.
- **Efeito na rodada retida:** o offset caía no meio de um registro. O `jq` parava no erro e as checagens de chaves de identidade e de query string contavam zero, e por isso passavam.
- **Correção:**
  - o export agora é anexado;
  - o passo lê só registros inteiros;
  - o passo falha com export ausente, truncado, indecodificável, sem chaves de atributo ou sem spans do web, e imprime o que inspecionou;
  - 8 casos novos de auto-teste.
- **Verificação:** a rodada 3 leu 5.242.895 bytes (618 registros, 43.930 chaves, 8.545 valores de spans do web), com 0 achados.
- **Impacto no P05 original:** o mesmo padrão afetava o passo 18 das rodadas do P05. A prova principal de A23 é `TestObservabilityRedactionAndCardinality`, que varre o export e tem controles positivos; ela passou em todas as rodadas.

### F04 (§6): procedimento de recuperação

Os comandos são `make live-permit` (só leitura) e `make resolve-live-permit`, descritos em `docs/operations/runbooks.md`, seção "Resolving an uncertain live permit". O procedimento verifica, nesta ordem:

1. vínculo e ambiente, permit e geração;
2. execução terminal e o próprio run do engine fechado;
3. tentativas rastreadas;
4. aposentadoria de cada processo, por um snapshot `docker inspect` tirado depois da confirmação e do bloqueio;
5. tipo de resolução exigido pelos fatos: `retired_without_send`, `known_completion` ou `provider_evidence` (este com referência do operador);
6. por fim o store, que relê os fatos do banco sob lock.

A evidência é gravada por origem: `machine`, `retirement` e `operator`, este com `verified: false`.

- Reservas, tentativas e resultados desconhecidos permanecem.
- Não existe opção de forçar.
- `simulated_completion` é recusado.
- Uma repetição idêntica devolve `already_resolved`; uma diferente é recusada.

## 4. Execução e resultados

| Verificação | Resultado | Evidência |
| --- | --- | --- |
| Regressão vermelha F01 (antes da correção) | falha esperada: liberação prematura e 1 requisição concorrente | `f01/01-…` |
| Três rodadas congeladas, 19 passos cada | 19/19 exit 0 nas três | `local-p05c-fresh2/`, `local-dev-320b422/`, `local-dev/` |
| Tentativa interrompida em `local-p05c-fresh` (`182fcf9`) | o smoke ainda esperava schema 5; tentativa mantida | `local-p05c-fresh-attempt1/README.md` |
| `make test-observability` com os testes revisados (`182fcf9`) | 4/4 | `f03/02-…` |
| Race detector focado (pacotes unitários alterados) | exit 0 | `c09/00-…` |
| `make check` local (`320b422`) | tudo passa, exceto `govulncheck` (vuln.go.dev bloqueado no sandbox) | `c09/01-…` |
| `make check` hospedado | `182fcf9` falhou (modelos gerados); `320b422` e `6de8264` passaram | `c09/02-…`, `c09/03-…`, `c09/04-…` |
| Wrapper real | `da01317` e a release final `local-2a1e3d1c7071` | `f04/03-…`, `f04/04-…` |

### Identidades de processo e eventos de barreira (F01/F02, rodada 3)

**`TestStaleOwnerPreSendBoundary`:**

- Claimant A: pid 6887 (processo `2a0b2ac7e521/6887/1244859`, sessão 1040). Claimant B: pid 6894 (sessão 1041).
- A segura a requisição confirmada na barreira do transporte.
- Nesta ordem, nenhum destes eventos produziu requisição concorrente nem liberação: tomada (takeover), admissão concorrente, liberação prematura, expiração do prazo, sessão do banco derrubada, linha terminal e geração maior.
- Ao retomar, A enviou 1 requisição (no máximo a original). Requisições concorrentes: 0.

**`TestStaleOwnerRecovery`:**

- O dono A (`2a0b2ac7e521/6850/1244664`) é morto na barreira, com 0 envios.
- A aposentadoria é provada e a evidência do provedor fica como entrada do operador não verificada.
- As reservas 905/512 e o prazo original são mantidos, e a tentativa fica `unknown`.
- Só então sai 1 requisição de substituição.

**`TestClaimantProcessesThroughDueAt`:**

- Claimant A: pid 6836 (sessão 668). Claimant B: pid 6843 (sessão 669).
- Há uma única admissão; B recebe `live_busy`.
- Os concorrentes enviam 0 requisições durante a chamada ao modelo, durante a espera de aprovação e depois da aprovação, antes do `dueAt`.
- Depois: uma liberação, um efeito, replays idempotentes e uma admissão posterior.

Os mesmos testes passaram nas rodadas 1 e 2, com outros PIDs.

### Recuperação: recusas e casos positivos

**`TestPermitRecoveryProcedure`** (Postgres real; engine e aposentadoria por worker falso):

- Recusas:
  - permit `held`;
  - sem run;
  - engine em execução, pausado ou de outra execução;
  - dono pausado ou ocioso;
  - outro ambiente;
  - geração errada;
  - resolução errada;
  - `simulated_completion`;
  - aposentadoria observada antes do bloqueio.
- Casos positivos:
  - `known_completion` depois que o dono saiu;
  - repetição idêntica aceita e repetição diferente recusada;
  - `retired_without_send` com o dono não confirmado cercado (0 envios).

**`TestDispatchGuards` e `TestDispatchMigrationOnRetainedRows`:** as guardas de `00007` e o comportamento em linhas antigas.

**Wrapper real** (`f04/04-…`, release final):

- A leitura sai com exit 0, e um ID desconhecido dá `execution_absent`.
- A validação de entrada acontece antes de qualquer chamada.
- As duas resoluções são recusadas com `binding_mismatch`.
- Nada mudou: permits, eventos e vínculo continuam em 0 antes e depois.

**Snapshots reais do Docker** (`f04/02-…`): os estados running, paused, restarted, stopped e removed de um container worker real foram regravados como testdata e são avaliados pelo código real do worker (`TestRecordedDockerSnapshots`).

**Evidência simulada, rotulada:** a "conclusão do provedor" nos fixtures é simulada e está marcada assim nos testes. Nenhum caminho de runtime aceita conclusão simulada.

## 5. Limitações para você aceitar ou recusar

1. **Resolução positiva só em fixtures.** O vínculo live só aceita um ambiente registrado `main` (Vertex), então um ambiente local nunca tem permit `uncertain`. O wrapper real só foi exercitado em leitura, validação e recusas.
2. **A fonte de aposentadoria é só local:** `docker inspect`. Em nuvem (P07) será preciso outra fonte (ADR-0011 A4).
3. **F02 usa o instante gravado no banco como `dueAt`.** É o instante que `CompleteFollowup` exige; o teste não usa o timer durável do Temporal. Esse timer é coberto pela suíte de workflows do P04, que rodou de novo em `*/12-workflows.log`. Considero esse o "caminho local real apropriado" que o prompt pede, mas a escolha merece a sua confirmação.
4. **O "reinício do banco" de F01 é o encerramento das sessões** (`pg_terminate_backend`), não um restart do container. A queda real do banco está em `TestMaestroDatabaseOutageAfterReservation` (P05-A17).
5. **O store confia nos fatos de engine e aposentadoria entregues pelo worker.** Ele relê os fatos do banco sob lock, mas o status do engine e o snapshot vêm do procedimento do worker. Não é uma superfície pública (ADR-0011 A4).
6. **O race detector cobriu só os pacotes unitários alterados.** A imagem do tester de integração não tem toolchain C, então a barreira e o transporte contado não rodaram com `-race`.
7. **Os procedimentos históricos `p03-evidence.sh` e `p04-evidence.sh` têm o mesmo padrão de checagem do export.** Não foram alterados, para evitar um refactor fora do escopo. Com o export agora anexado, o offset deles volta a ser válido, mas um erro de `jq` ainda não os faz falhar.
8. **O export de traces local agora cresce** até a limpeza do diretório privado (5,1 MB no `local-dev` hoje).

## 6. Revisão independente

Um subagente revisou de forma independente a fronteira de corrida, a propagação de erros de evidência e as pré-condições da recuperação. Achados e disposição:

1. **Worker antigo depois de `00006`:** podia reservar sem identidade. Resolvido com `00007` (default `false`) e a flag explícita no INSERT.
2. **Snapshot sem instante:** resolvido com `capturedAt`, a checagem no store de observação posterior ao bloqueio, o endurecimento do script e o rótulo de origem.
3. **Comando documentado nunca executado:** resolvido com snapshots reais do Docker regravados e o wrapper real em leitura e recusas.
4. **Ordem dos controles no Loki:** controles primeiro, com trace IDs, e a consulta de labels com janela.
5. **Checagem do não amostrado com o Collector parado:** movida para depois do restore, com controle amostrado e 404 de corpo vazio.
6. **Guardas no banco:** `00007` e `TestDispatchGuards`.
7. **O store confia no chamador:** documentado (limitação 5), sem mudança de código.
8. **`dueAt` pelo relógio do banco e "restart" do banco por sessão:** registrados como limitações 3 e 4.
9. **Erros do leak scan e dos milestones, e o `outcome_code` da cerca:** corrigidos.

## 7. Avisos encontrados durante a execução

- **Smoke:** a 1ª rodada congelada parou no smoke, que esperava schema 5. Corrigido em `d6bbdc1`; a tentativa foi mantida e o novo ambiente vazio é `local-p05c-fresh2`.
- **Modelos gerados:** o `make check` hospedado em `182fcf9` falhou por drift dos modelos gerados. Eu não tinha rodado `make generate` depois de `00006`; corrigido em `320b422`.
- **Export de traces:** o aviso `jq` do passo 18 revelou o achado novo de F03 (§3), corrigido em `8542cf1`.
- **Mensagem de recusa:** o wrapper imprimia "reconcile refused" para recusas de permit; corrigido em `da01317`.
- **`govulncheck` local:** continua bloqueado pela rede do sandbox; o gate é o run hospedado.
- **Logs do web:** os anteriores ao reboot do container do agente (~15:26) se perderam. Não afetam as portas.

## 8. Documentos atualizados

- `docs/execution/status.md`
- `docs/execution/evidence-index.md` (seção nova de correções; as linhas reabertas apontam para ela)
- `docs/delivery/implementation-plan.md`
- `docs/delivery/acceptance.md`
- `docs/operations/runbooks.md`
- ADR-0011 A4 e ADR-0008 A4
- `docs/architecture/maestro-and-workflows.md`
- `docs/engineering/local-foundation.md`
- `CHANGELOG.md`

`docs/platform/observability-and-finops.md` foi revisado e não precisou mudar: ele não descreve o caminho de evidência dos testes, o export em arquivo nem o permit.

## 9. Recursos retidos e candidatos a limpeza

Nada foi removido.

| Recurso | Observação |
| --- | --- |
| Volumes `rdv2-local-p05c-fresh_*` | tentativa interrompida |
| Volumes `rdv2-local-p05c-fresh2_*` | rodada 1 |
| Volumes `rdv2-local-p05-verify_*` | desenvolvimento e par de isolamento; em execução |
| Volumes `rdv2-local-p05-fresh_*` | P05 original |
| Volumes `rdv2-local-dev_*` | retido; manter |
| Worktree `/tmp/p05c-helper` | com o symlink `node_modules`; e o branch `ci/rdv2-ws-p05-corrections-source-check` |
| Diretório `/tmp/p05c` | 3,1 MB; logs de trabalho |
| Imagens `rdv2-*` intermediárias | `local-3cdc5870affc`, `local-5493c49c3b9d`, `local-7c5b2c3246d2`, `local-93463a45eb4b`, `local-95032f83cdad`, `local-eb6d50882a40`, `local-ed83b1d2614d`, `local-f618ed34eadb`; manter a final `local-2a1e3d1c7071` |
| Exports `artifacts/private/environments/*/otel/traces.jsonl` | privados, ignorados pelo Git |
| Itens do P05 original (relatório P05 §9) | `/tmp/p05`, `/tmp/p05-base`, `/tmp/p05-helper`, `/tmp/p05-genai` e o branch `ci/rdv2-ws-p05-source-check` |

## 10. Limites explícitos da evidência

- A jornada local é determinística e o transporte local é controlado.
- Vertex real não foi executado, o GCP não foi implantado e não há release nova.
- F01/F02 provam a fronteira local, não que pedidos reais a um provedor se sobrepuseram.
- A resolução positiva de um permit só existe em fixtures.

## 11. Próxima ação

1. Revisar o [PR #10](https://github.com/guiofsaints/rdv2-lab/pull/10) e as limitações do §5.
2. A integração em `main` (fast-forward até o head revisado, levando junto o registro do PR #9) precisa da sua aprovação explícita.
3. A limpeza do §9 é uma decisão separada.

O P06 não começou.
