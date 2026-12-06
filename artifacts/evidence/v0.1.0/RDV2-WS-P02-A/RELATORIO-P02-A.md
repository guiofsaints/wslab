# Relatório RDV2-WS-P02-A — correção dos defeitos restantes do P02 e fechamento da verificação

Data: 2026-12-06 (America/Sao_Paulo). Atualizado às 06:10 com a integração em `main` e o adiamento do plano Pro. Repositório privado `guiofsaints/rdv2-lab` (`github:1485075807`).

## Resumo

Os oito achados da revisão (F01–F03, G01–G04, W01) foram reproduzidos, corrigidos e verificados. O `make check` completo passou no código corrigido `1b6d40c` em runner hospedado do GitHub ([run 47629333594](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594), `make_check_exit=0`, `No vulnerabilities found.`). A bateria de runtime passou em 12 de 12 etapas no `local-dev` retido e no `local-closeout` atualizado. A primeira atualização P01→P02 sobre armazenamento retido agora tem transcrição completa, numa fixture reconstruída e identificada como tal.

**Estado do P02: `verified`.** A pedido seu, o P02 e as correções foram integrados em `main` pelo [PR #1](https://github.com/guiofsaints/rdv2-lab/pull/1), que agora aponta para `471170f`. A proteção do lado do servidor (parte do A03) ficou `deferred` por decisão sua: o plano Pro fica para depois. Nenhuma tag ou release foi criada e o P03 não foi iniciado.

## 1. Branch, head e caminhos alterados

- Branch de trabalho: `fix/rdv2-ws-p02-a-closeout-corrections`, criada a partir de `717cd5f` (fonte revisada do P02) e enviada sem force.
- Commits de código, todos com `Refs: RDV2-WS-P02-A`:
  - `df6422e` `fix(identity): correct browser logout, late refresh and profile sequencing`
  - `3dc225d` `fix(release): validate prepared releases, rc precedence and event changelog ranges`
  - `8370049` `fix(platform): record the real build source ref for local environments`
  - `1b6d40c` `test(repo): lint build-tagged test code and check its close errors`
- Depois de `1b6d40c` vem um commit só de documentação e evidências (índice, status, este relatório e os arquivos em `artifacts/evidence/v0.1.0/RDV2-WS-P02-A/`). Ele não altera código, configuração nem testes.
- Branch auxiliar nova: `ci/rdv2-ws-p02-a-corrected-source-check`, commit `c8405a1`. Ela contém só o workflow `p02-a-check-once.yml`, que faz checkout explícito de `1b6d40c`. O helper antigo `ci/rdv2-ws-p02-fixed-source-check` não foi reaproveitado.

| Caminho | Motivo |
| --- | --- |
| `apps/web/app/auth/lifecycle.ts` (novo), `lifecycle.test.ts` (novo) | F02: ciclo de vida da sessão com época, aposentadoria do adapter antigo e limpeza dos tokens que ele instala depois; 7 testes unitários que reproduzem a ordem real do `keycloak-js` 26.2.5 |
| `apps/web/app/auth/session.ts` | F01/F02: logout por POST do adapter oficial, sessão local encerrada antes, limpeza do adapter e só do formulário de logout criado pela operação |
| `apps/web/app/auth-panel.tsx` | F03: sequência própria para leituras de contato; `/me` só é descartado por troca de sessão; botão Ler desabilitado enquanto o perfil carrega |
| `apps/web/package.json`, `apps/web/tsconfig.json` | Script `test` (Node test runner) e importação de `.ts` para os testes unitários |
| `database/seeds/p02-fixtures.json`, `ops/rdv2.sh` (senhas) | Persona sintética `multi-tenant-operator`, com duas associações, para o teste do seletor de tenant (F03) |
| `tests/e2e/session-lifecycle.spec.ts` (novo), `tests/e2e/fixtures.ts`, `tests/e2e/evidence.spec.ts` | 10 testes de navegador para F01–F03 e o teste de logout com o Keycloak parado, que verifica os logs reais da entrada |
| `ops/conventions/conventions.mjs`, `conventions.test.mjs` | G01–G03: release preparada declarada, precedência SemVer com `-rc.N` e faixa do CHANGELOG por evento; 7 fixtures novas (25 no total) |
| `config/repository-conventions.json` | Campo `release.prepared` (hoje `null`) |
| `.github/workflows/repository-conventions.yml`, `ops/conventions/hooks/pre-push`, `Makefile` | G03: `EVENT_NAME`, `BASE_REF` e `BEFORE_REF` vêm do evento confiável |
| `ops/rdv2ctl/main.go`, `main_test.go`, `ops/rdv2.sh` (build/status) | G04: o build grava o ref real (`refs/heads/<branch>` ou `detached`) no `build.env` e nos labels das imagens |
| `config/environments/local-{dev,verify,closeout}.yaml`, `internal/platform/environment/environment.go`, fixture `main-from-build-ref.yaml` | G04: registros locais declaram `source.ref: from-build`; `from-build` é recusado fora de `local` |
| `tests/smoke/smoke_test.go` | G04: `TestBuildRecordsItsSourceRef`; W01: `Close` com erro verificado |
| `tests/entry/headers_test.go` | W01: erros de `Close`/`ReadAll` verificados com mensagem útil |
| `ops/rdv2.sh` (check) | W01: nova etapa "golangci-lint (tagged tests)" e etapa "web unit tests" no `make check` |
| `ops/evidence/p02-evidence.sh` | Seed esperado passa de 6 para 8 linhas verificadas (nova persona) |
| Docs: `CONTRIBUTING.md`, ADR-0009, ADR-0013, ADR-0014, playbooks `repository-conventions` e `release-recovery`, `identity-and-security.md`, `local-foundation.md`, `README.md`, `CHANGELOG.md` | Seção 6 |

## 2. Resultado por achado

| Achado | Reproduzido antes | Corrigido | Verificado depois |
| --- | --- | --- | --- |
| F01 hint do logout em URL e log de erro | Sim. O teste de logout POST falhou (logout era GET com `id_token_hint`). Com o Keycloak parado, um hint sintético via GET apareceu em 1 linha do log de erro da entrada; via POST, em 0 | `df6422e` | Sim. 3 testes F01 e o teste de queda (entrada real, Keycloak parado, 502/504) passaram: 0 JWT, 0 marcador e 0 `id_token_hint` nos logs. O log de erro do Nginx continua ligado |
| F02 refresh tardio reinstala tokens | Sim. Teste de navegador (tokens encontrados na página) e cópia mutada do wrapper (2 de 7 testes falham) | `df6422e` | Sim. 7/7 testes unitários e 2 testes de navegador (varredura do heap: 0) |
| F03 `/me` perdido ao editar o contato | Sim. 3 testes F03 falharam: o perfil não carregava e o seletor não aparecia | `df6422e` | Sim. 5 testes F03, incluindo o de múltiplas associações e a troca de tenant com resposta retida |
| G01 release estável preparada impossível | Sim. 2 fixtures falharam | `3dc225d` | Sim. 25/25 fixtures; nenhuma tag criada |
| G02 precedência de RC | Sim. A matriz falhou (`rc.1` depois de `rc.2` era aceito) | `3dc225d` | Sim. Matriz completa da seção 6 do prompt |
| G03 faixa do CHANGELOG em `main` | Sim. As fixtures de pushes consecutivos e de entradas confiáveis falharam | `3dc225d` | Sim. Fixtures e CI com `EVENT_NAME=push` e `BEFORE_REF` (runs 47628075210 e 47629333491) |
| G04 `source.ref: refs/heads/main` em build de branch de trabalho | Sim. O registro dizia `main`, mas `629dd90` não está em `main` e o build não gravava ref | `8370049` | Sim. Smoke `TestBuildRecordsItsSourceRef`, teste do `rdv2ctl` (branch de trabalho, branch também contido em `main`, detached) e `/version` |
| W01 lint do código de teste com tags | Sim. 4 achados `errcheck` (2 em entry, 2 em smoke) escondidos atrás de `0 issues.` | `1b6d40c` | Sim. `0 issues.` com tags, nova etapa no `make check` e `make test-entry` exit 0 |

Nenhum achado foi refutado.

## 3. Comandos, runs, SHAs e saídas

| O quê | Fonte | Resultado |
| --- | --- | --- |
| `make check` completo, hospedado | `1b6d40c` (helper `c8405a1`) | [run 47629333594](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594), job `146017988000`, 08:43–08:48 UTC. Ubuntu 24.04 (imagem `20261129.29.1`), Go 1.26.11, Node 24.23.0, pnpm 10.34.9. 15 grupos de checagem, `0 issues.` duas vezes, `No vulnerabilities found.`, 8 saídas geradas determinísticas, 25 fixtures, 10 commits validados, `make_check_exit=0` |
| `make check` local | `1b6d40c` | Exit 2. Só o `govulncheck` falhou, porque o sandbox não alcança o vuln.go.dev; todo o resto passou |
| CI `repository-conventions` | `1b6d40c` | [run 47628075210](https://github.com/guiofsaints/rdv2-lab/actions/runs/47628075210): sucesso |
| CI `repository-conventions` | helper `c8405a1` | [run 47629333491](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333491): sucesso |
| `ops/evidence/p02-evidence.sh local-dev` | release `local-5fdcbc95e40b` | 12/12 etapas exit 0; 25 testes de navegador (incluindo os dois de queda); redação com 0 marcadores |
| `ops/evidence/p02-evidence.sh local-closeout` | mesma release, armazenamento atualizado | 12/12 etapas exit 0; 25 testes de navegador; redação com 0 marcadores |
| `make smoke ENV=local-dev` | mesma release | exit 0 |
| Fixture de atualização C11 | P01 `304864c` (`local-ee6e8249024b`) → `1b6d40c` | Todas as etapas com exit 0. A primeira comparação saiu com exit 1 por um padrão errado no meu script de comparação; a releitura corrigida saiu com exit 0. As duas ficaram guardadas |

**Identidade do build corrigido:** fonte `1b6d40c`, estado `clean`, ref `refs/heads/fix/rdv2-ws-p02-a-closeout-corrections`, digest de conteúdo `sha256:5fdcbc95e40b…0074`, release `local-5fdcbc95e40b`.

**Avisos e observações:**

1. **IDs de imagem locais.** Os IDs mudaram entre dois builds da mesma fonte: api `7e4e3f24…` no `local-dev` e `fc303877…` depois. A data de criação da configuração não mudou. Este Docker usa o image store do containerd, e o ID local não identifica o artefato. A identidade vale pela revisão e pelo digest de conteúdo; digests de registro só existem a partir do P07.
2. **Erro feio do verificador de commits.** Num worktree sem `node_modules`, o `conventions.mjs` falha com `TypeError` em vez de uma mensagem clara, porque o commitlint não pôde ser executado. A falha é segura: o commit foi recusado. Instalei as dependências e repeti. Correção sugerida para depois: verificar `r.error`.
3. **Contadores do seed.** O primeiro seed diz "10 rows created" (inclui 2 tenants) e os seguintes dizem "8 existing rows verified" (não contam tenants). É uma assimetria só de mensagem.
4. **Claude in Chrome.** Há um navegador conectado, mas não foi necessário: a API confirmou a restrição de plano e não havia mudança de configuração possível.

## 4. Matriz P02 A01–A19 revisada

"Antes" preserva a evidência original do P02 (`629dd90`/`717cd5f`). "P02-A" lista só o que as novas execuções acrescentam (`1b6d40c`/`local-5fdcbc95e40b`).

| ID | Estado | Antes | P02-A |
| --- | --- | --- | --- |
| A01 | verified | preflight, base `304864c` | preflight novo; clone do Windows inspecionado só para leitura |
| A02 | verified | convenções nos 6 commits do P02 | 4 correções e o helper validados por hooks, `make check-conventions` e CI |
| A03 | implemented; proteção no servidor `deferred` (sua decisão, plano Pro depois) | 18 fixtures, hooks, CI | fixtures G03 e entradas do evento; rulesets 403 (plano), proteção 403, `main.protected=false` |
| A04 | verified | fixtures de release (reabertas por G01/G02) | G01/G02 25/25 |
| A05 | verified | provisionamento, seed duas vezes, restart | rerun no `local-dev`; primeira atualização em fixture reconstruída |
| A06 | verified | discovery/JWKS, cabeçalhos da entrada | rerun em dois ambientes |
| A07 | verified | PKCE, refresh, logout (reabertos por F01/F02) | testes F01/F02 e logout durante a queda |
| A08 | verified | 21 casos inválidos de token (`exp` obrigatório; `nbf`/`iat` validados quando presentes) | código igual; `make check` hospedado |
| A09 | verified | realm estrangeiro rejeitado | rerun em dois ambientes |
| A10 | verified | política em Go; experiência do perfil reaberta por F03 | testes F03, incluindo múltiplas associações |
| A11 | verified | campo do viewer, 404 idênticos | rerun |
| A12 | verified | pool `MaxConns=1` | rerun |
| A13 | verified | fachada compartilhada, fronteiras | `make check` hospedado |
| A14 | verified | contratos, RFC 9457/6750 | `make check` hospedado e rerun |
| A15 | verified | resposta tardia após logout (reaberto por F01–F03) | testes F01–F03 e testes unitários do ciclo de vida |
| A16 | verified | rotação, queda e recuperação | rerun |
| A17 | verified | trace context, redação 0 | rerun e varredura dos logs da entrada no logout com queda |
| A18 | verified | `717cd5f`: run 47622916705 exit 0 | `1b6d40c`: run 47629333594 exit 0 |
| A19 | verified | documentos do P02 | documentos desta correção; você aceitou o incremento ao pedir a integração |

Aceite P02-A:

| Itens | Estado |
| --- | --- |
| C01–C12 | verified. C11 em fixture reconstruída: armazenamento criado aqui pela release P01, não um volume anterior ao P02 |
| C13 | Configurações conferidas; proteção `deferred` por sua decisão |
| C14, C15 | verified |

Detalhes e caminhos de cada evidência: [índice de evidências](../../../../docs/execution/evidence-index.md#rdv2-ws-p02-a-local-2026-12-06).

## 5. Estado remoto e integração em `main`

**Como integrei.** Abri o [PR #1](https://github.com/guiofsaints/rdv2-lab/pull/1) do branch de correção para `main`. Esperei o check `repository-conventions` passar no head do PR ([run 47631348094](https://github.com/guiofsaints/rdv2-lab/actions/runs/47631348094)). Depois avancei `main` por fast-forward, de `304864c` para `471170f`, com um push normal, sem force. O GitHub marcou o PR como `merged`. O check do push em `main` também passou ([run 47631528809](https://github.com/guiofsaints/rdv2-lab/actions/runs/47631528809)).

Não usei o botão "Rebase and merge" porque ele recria todos os commits com SHAs novos. Isso desligaria a evidência dos commits testados (`1b6d40c` e os demais). O fast-forward mantém em `main` exatamente os SHAs verificados, em histórico linear, sem nenhum merge commit. O push foi feito com a credencial do GitHub desta sessão, por isso aparece como seu.

**Estado relido depois da integração (2026-12-06 09:10 UTC):**

- O repositório é privado.
- `main` é a branch padrão, em `471170f`, e contém P01, P02 e P02-A.
- `allow_merge_commit=false`, `allow_squash_merge=false`, `allow_rebase_merge=true`.
- `main.protected=false`.
- A API de rulesets e a de regras da branch respondem 403 "Upgrade to GitHub Pro or make this repository public".
- A API de proteção de branch responde 403 "Resource not accessible by integration".
- Não há tags. Há o PR #1, integrado.

Nenhuma configuração foi alterada. A proteção no servidor (check obrigatório, histórico linear forçado, bloqueio de force push) continua inativa até o plano Pro. Enquanto isso vale a regra do CONTRIBUTING: quem integra confere o check verde no head do PR e no push em `main`, como fiz aqui.

Este commit de documentação entra em `main` pelo mesmo caminho, num segundo PR.

## 6. Documentação, ADRs, skills e CHANGELOG

- **CONTRIBUTING:** faixas por evento confiável, release preparada versus publicada, ordem de RC e o estado real da ativação remota.
- **ADR-0014, Emenda A1:** releases preparadas, precedência, faixas por evento e estado remoto observado. A decisão original e a baseline `304864c` ficaram preservadas.
- **ADR-0009, Emenda A3:** ordem de release em seis passos. **ADR-0013, Emenda A1:** proveniência local da fonte.
- **Playbooks** `repository-conventions` e `release-recovery`: atualizados.
- **Identidade:** `identity-and-security.md` descreve o logout POST, a limpeza da instância aposentada e as sequências separadas de sessão, perfil e contato. O texto não afirma revogação instantânea de tokens já emitidos.
- **Skills:** o wrapper `rdv2-repository-workflow` continua apontando para o playbook canônico. A skill do commitlint e o seu pin não mudaram (o `make check` confirmou o conteúdo pinado).
- **CHANGELOG `Unreleased`:** Added (seed com quatro usuários), Changed (lint com tags e testes unitários web no `make check`) e Fixed (logout, ciclo de vida da sessão, verificações de release, gate do CHANGELOG, proveniência do build). Nenhuma versão, tag ou publicação.
- **Correções ao relatório histórico do P02, registradas no índice sem editar o arquivo original:**
  - o sexto commit é `717cd5f`;
  - o verificador exige `exp` e valida `nbf`/`iat` quando presentes;
  - a linha sobre o clone do Windows era uma observação daquele momento. Reinspecionei hoje, só leitura: `feat/rdv2-ws-p02-identity-authorization` em `717cd5f`, limpo. O clone não tem a branch de correção.

## 7. Inventário de limpeza (nada foi apagado)

| Item | Para que serviu | Tamanho aproximado |
| --- | --- | --- |
| Volume `rdv2-local-closeout_pgdata` | Fixture reconstruída do C11 (P01 → P02) | 81 MB |
| Volume `rdv2-local-verify_pgdata` | Alvo de armazenamento novo do P02 | 81 MB |
| Volume `rdv2-local-dev_pgdata` | Ambiente retido (P01 reconstruído, depois P02) | 81 MB |
| Worktree `/home/user/rdv2-p01-baseline` (`304864c`) | Criação do armazenamento P01 da fixture | 607 MB |
| Worktree `/tmp/p02a-helper` (branch auxiliar) | Commit do workflow do `make check` hospedado | 43 MB |
| `/tmp/rdv2-p02a-mutation-*`, `/tmp/rdv2-p02a-w01-*` | Reprodução de F02 (cópia mutada) e de W01 | 4 MB |
| `/tmp/formtest`, `/tmp/c1tree`, `/tmp/c2tree`, `/tmp/c11` | Experimento do formulário POST, árvores de G04 e driver do C11 (copiado para a evidência) | 7 MB |
| `tests/e2e/test-results/` | Saída do Playwright (ignorada pelo Git) | 8 KB |
| Imagens locais antigas `rdv2-*` (releases anteriores e sem tag) | Builds intermediários | parte dos 1,6 GB recuperáveis |
| Branches auxiliares remotas `ci/rdv2-ws-p02-fixed-source-check` e `ci/rdv2-ws-p02-a-corrected-source-check` | Workflows de checagem única | — |
| Branches remotas `feat/rdv2-ws-p02-identity-authorization` e `fix/rdv2-ws-p02-a-closeout-corrections` | Já contidas em `main`; podem ser apagadas ou congeladas como históricas | — |

O artifact hospedado `P02-A-make-check-1b6d40c` expira em 14 dias. O log do job já está guardado em `external-check/`.

## 8. Próxima ação permitida

1. Decidir sobre a limpeza da seção 7.
2. Quando quiser, pedir o refinamento do P03. Ele não foi iniciado.
3. Mais tarde, com o plano Pro, ativar `repository-conventions` como check obrigatório em `main`, com histórico linear e bloqueio de force push e de exclusão.

## Adendo de 2026-12-06 (fechamento pós-verificação do P02)

As observações acima ficam como estavam, com as datas de quando foram feitas. Este adendo registra o que veio depois e corrige duas formulações.

- **Evento posterior.** O PR #2 (documentação e evidência da integração, head `183a825`) passou no check (run 47631855015) e foi integrado em 2026-12-06 às 06:14:02 (America/Sao_Paulo) por fast-forward `471170f..183a825`. O check do push em `main` passou (run 47632004868). Quando este relatório foi escrito, `main` estava em `471170f`. O `make check` completo continua valendo só para `1b6d40c`; ele não rodou em `183a825`, que só acrescenta documentação e evidência.
- **IDs de imagem (correção da seção 3, "Avisos e observações", item 1).** Leia assim: builds da mesma fonte registrada tiveram IDs locais diferentes, e a causa não foi estabelecida. Revisão e digest de conteúdo iguais identificam as entradas do build. Eles não provam que as imagens são idênticas byte a byte. A frase sobre o image store do containerd e sobre a identidade "valer" pela revisão e pelo digest não tinha evidência.
- **Correções de RC (G01/G02).** Elas validam a ordem das versões e a preparação da release. Não demonstram a promoção de uma RC para a versão estável com os mesmos artefatos. Esse requisito ficou registrado no plano (T07) para o P07/P08.
- **Limpeza.** O inventário da seção 7 foi refeito pelo fechamento pós-verificação, com a lista exata e o estado de cada item; veja o relatório desse fechamento.

