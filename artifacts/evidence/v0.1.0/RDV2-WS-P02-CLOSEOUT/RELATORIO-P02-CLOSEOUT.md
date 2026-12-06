# Relatório — RDV2-WS-P02, fechamento pós-verificação (manutenção)

**Data:** 2026-12-06 (America/Sao_Paulo). **Branch:** `fix/rdv2-ws-p02-build-ref-safety`, criado a partir de `183a825` (`main`). **PR:** [#3](https://github.com/guiofsaints/rdv2-lab/pull/3), aberto e **não integrado**. **Estado:** o P02 continua `verified`; a aplicação no servidor do A03 continua `deferred`; o P03 não começou.

## 1. Resultado

- As duas fronteiras do shell agora tratam o ref Git como dado. Antes, um nome de branch com `$()`, crase ou `;` executava código no `make build`. Um `build.env` editado executava código nos comandos seguintes, e chaves arbitrárias entravam no ambiente. Agora o `rdv2ctl` recusa refs fora de `refs/heads/[A-Za-z0-9._/-]+`. O `ops/rdv2.sh` lê a saída do `source-id` e o `build.env` só com as chaves esperadas, atribuindo os valores literalmente. Não há mais `eval` nem `source` nesse caminho. Branches da política, `detached` e `unborn` continuam iguais.
- Quando o commitlint falta, o checker agora diz "commitlint is not installed" e indica `make bootstrap`, em vez de um TypeError. Ele continua saindo com erro e não instala nada.
- A política de histórico linear foi alinhada ao que de fato usamos. A Emenda A2 do ADR-0014 (datada, sem renumerar), o CONTRIBUTING, o playbook (novo passo 7) e o wrapper do repositório estabelecem quatro regras:
  - o fast-forward para um descendente revisado e testado mantém os SHAs;
  - o "Rebase and merge" do GitHub cria SHAs novos, e a evidência precisa ser religada a eles;
  - nunca usar fast-forward para contornar uma proteção ativa;
  - enquanto o A03 estiver adiado, quem integra confere e registra os dois checks.

  A skill vendorizada não mudou.
- Redação temporal e de proveniência:
  - o merge do PR #2 entrou como evento datado: 06:14:02, head `183a825`, check do push em `main` verde;
  - a frase sobre IDs de imagem agora diz só o que foi observado;
  - o relatório P02-A ganhou um adendo datado;
  - a promoção de RC para estável com artefatos idênticos ficou registrada como requisito futuro no plano (T07).
- O `make check` completo passou no SHA exato da manutenção, `6fa5568`, no GitHub Actions. Usei um branch auxiliar novo, sem reaproveitar os anteriores.

## 2. Commits

| Commit | Conteúdo |
| --- | --- |
| `d92e3a7` | `fix(platform)`: ref como dado nas duas fronteiras, teste novo `ops/rdv2ctl/shell_boundary_test.go`, `local-foundation.md`, CHANGELOG |
| `3ce118d` | `fix(repo)`: diagnóstico do commitlint ausente, regressão, CHANGELOG |
| `468b4eb` | `docs(repo)`: ADR-0014 A2, CONTRIBUTING, playbook, wrapper, índice de ADRs |
| `6fa5568` | `docs(docs)`: evento do PR #2, IDs de imagem, adendo P02-A, requisito de promoção de RC (T07), linha do P02 no plano |
| último commit do PR | só documentação e evidência (este relatório, `status.md`, índice de evidência, logs) |

## 3. Matriz de verificação

| SHA | Check | Comando ou URL | Saída | Evidência |
| --- | --- | --- | --- | --- |
| `183a825` + só o teste novo | 5.1 antes | `go test -count=1 -run TestBuildSourceRefIsDataAtBothShellBoundaries -v ./ops/rdv2ctl/` | 1. Falharam 10 de 13 subtestes. Os marcadores m1, m2 e m4 foram criados na fronteira do `source-id`, e m5 a m7 ao carregar o `build.env`. `BASH_ENV`, `PATH` e uma chave com espaço foram aceitos. As 3 idas e voltas de refs válidos passaram. | `regressions/5.1-source-ref-before.log` |
| correção aplicada (= `d92e3a7`) | 5.1 depois | o mesmo, mais `go test -count=1 ./ops/rdv2ctl/` | 0 (13/13), pacote 0 | `regressions/5.1-source-ref-after.log` |
| checker de `183a825` | 5.2 antes | `node --test --test-name-pattern 'missing commitlint' ops/conventions/conventions.test.mjs` | 1 (TypeError) | `regressions/5.2-commitlint-missing-before.log` |
| correção aplicada (= `3ce118d`) | 5.2 depois e caminho normal | o mesmo; diagnóstico numa cópia sem `node_modules`; suíte completa | 0; diagnóstico com exit 1 indicando `make bootstrap`; 26/26 | `regressions/5.2-commitlint-missing-after.log` |
| `6fa5568` | build, proveniência, smoke | `make build`, `make up`, `make seed`, `make smoke ENV=local-dev`, rótulos das imagens contra o `build.env`, `make status`, `make down` | 0 em todos | `runtime/local-dev/01` a `06` |
| `6fa5568` | `make check` local | `make check` | 2: falhou só o `govulncheck` (vuln.go.dev bloqueado no sandbox) | `check/01-local-make-check.log` |
| `6fa5568` | `make check` completo | [run 47658007075](https://github.com/guiofsaints/rdv2-lab/actions/runs/47658007075), job `146108837281`, helper `dcb7b5a` no branch novo `ci/rdv2-ws-p02-closeout-maintenance-check` | `make_check_exit=0`, `No vulnerabilities found.`, `0 issues.` duas vezes, 26 fixtures, 16 commits validados | `external-check/P02-CLOSEOUT-make-check-job-146108837281.log` |
| `6fa5568` | `repository-conventions` no push do branch | [run 47657922143](https://github.com/guiofsaints/rdv2-lab/actions/runs/47657922143) | success | `external-check/P02-CLOSEOUT-branch-push-conventions-job-146108553934.log` |
| `183a825` | leitura da integração anterior | `gh api` dos PRs #1 e #2 e das runs | PR #2 integrado em 09:14:02Z, run 47632004868 success | `remote/01-pr-integration-readback.log` |

O `make check` completo **não** rodou no commit de evidência do PR, que muda só documentação e evidência. O check desse head é o `repository-conventions` do PR #3. Também não rodou em `183a825`.

## 4. Limpeza: estado por objeto

Nenhum item foi removido. A limpeza só seria executada com uma instrução explícita de executá-la, e o "continue" não é isso. Executor: contêiner Linux deste ambiente, com diretório Git comum em `/home/user/rdv2-lab/.git` e contexto Docker `default`. O inventário só de leitura está em `cleanup/01-inventory.log`. O clone do Windows fica em outra máquina e não foi tocado.

| # | Objeto | Tamanho | Pré-condição verificada | Comando proposto (sem force, sem curinga) | Estado |
| --- | --- | --- | --- | --- | --- |
| L1 | worktree `/home/user/rdv2-p01-baseline` (`304864c`, detached) | 607 MB | Nenhuma alteração rastreada. A única entrada não rastreada é o link simbólico `artifacts/private` → `/home/user/rdv2-lab/artifacts/private`. Por causa dele, o `git worktree remove` sem force recusa. | `unlink /home/user/rdv2-p01-baseline/artifacts/private` (remove só o link); conferir `test -s /home/user/rdv2-lab/artifacts/private/ca/rootCA.pem`; `git worktree remove /home/user/rdv2-p01-baseline` | aguardando aprovação |
| L2 | worktree `/tmp/p02a-helper` (`c8405a1`) | 629 MB | Limpo. O branch local é igual ao remoto, que fica preservado. | `git worktree remove /tmp/p02a-helper` | aguardando aprovação |
| L3 | `/tmp/rdv2-p02a-mutation-dMLZ` | 20 KB | Cópia mutada da reprodução de F02. Sem `.git`. | `rm -r -- /tmp/rdv2-p02a-mutation-dMLZ` | aguardando aprovação |
| L4 | `/tmp/rdv2-p02a-w01-lLAf` | 3,8 MB | Árvore da reprodução de W01. Sem `.git`. | `rm -r -- /tmp/rdv2-p02a-w01-lLAf` | aguardando aprovação |
| L5 | `/tmp/formtest` | 8 KB | Experimento do formulário POST | `rm -r -- /tmp/formtest` | aguardando aprovação |
| L6 | `/tmp/c1tree` | 3,2 MB | Árvore de G04 | `rm -r -- /tmp/c1tree` | aguardando aprovação |
| L7 | `/tmp/c2tree` | 3,4 MB | Árvore de G04 | `rm -r -- /tmp/c2tree` | aguardando aprovação |
| L8 | `/tmp/c11` | 20 KB | O `run.sh` é idêntico ao `c11-driver.sh` da evidência (sha256 `829731fb…`). O `run.out` repete as saídas já registradas no `commands.tsv`. | `rm -r -- /tmp/c11` | aguardando aprovação |
| L9 | `tests/e2e/test-results/` | 8 KB | Ignorado pelo Git (só `.last-run.json`) | `rm -r -- tests/e2e/test-results` | aguardando aprovação |
| L10 (opcional) | branches `feat/rdv2-ws-p02-identity-authorization` (`717cd5f`) e `fix/rdv2-ws-p02-a-closeout-corrections` (`183a825`), local e remoto | — | Os heads local e remoto estão contidos em `main`, e nenhum worktree usa esses branches. | `git push origin --delete <branch>` e `git branch -d <branch>` | aguardando aprovação |
| N1 | worktree `/tmp/rdv2-closeout-helper` (criado neste fechamento) | 630 MB | Limpo. O branch auxiliar foi enviado e o log do job está guardado. | `git worktree remove /tmp/rdv2-closeout-helper` | aguardando aprovação |
| N2 | `/tmp/closeout-fix-backup`, `/tmp/rdv2-closeout-5.2-6Yfa` e arquivos de rascunho `/tmp/msg1.txt` a `/tmp/msg4.txt`, `/tmp/msgh.txt`, `/tmp/51after.txt`, `/tmp/52full.txt`, `/tmp/52.err`, `/tmp/prev-helper.yml`, `/tmp/pr-body.md`, `/tmp/pr.json` | ~140 KB | Criados neste fechamento. O conteúdo útil já está nos commits ou na evidência. | `rm -r --` em cada caminho exato | aguardando aprovação |

**Preservados (fora da limpeza):**
- os volumes `rdv2-local-dev_pgdata`, `rdv2-local-verify_pgdata` e `rdv2-local-closeout_pgdata`;
- todas as imagens `rdv2-*`, sem prune (a nova release é `local-12973645f78f`);
- toda a evidência, as credenciais, o material TLS e as fixtures privadas;
- os branches `main`, `p01/local-foundation`, `verification/p01-check-4ade523` e `fix/rdv2-ws-p02-build-ref-safety` (PR #3);
- os helpers remotos `ci/rdv2-ws-p02-fixed-source-check`, `ci/rdv2-ws-p02-a-corrected-source-check` e `ci/rdv2-ws-p02-closeout-maintenance-check`.

## 5. Limites e observações

- O sandbox continua sem acesso a vuln.go.dev, por isso o `make check` completo precisou do caminho externo.
- A regra de caracteres do ref vale só para builds. O padrão de branches do CONTRIBUTING já produz apenas nomes nesse conjunto.
- Nada roda agora (`make down ENV=local-dev`).
- Nenhuma tag, release, mudança de visibilidade ou plano do GitHub foi feita.

## 6. Decisões pendentes

1. **Integrar o PR #3.** Pede autorização nova. Depois do check verde no head do PR, o plano é o fast-forward de `main` para esse head, sem force, seguido do check do push em `main` (ADR-0014 A2).
2. **Limpeza.** Aprovar a lista da seção 4, inteira ou em parte. Ou não aprovar, e então tudo fica como está.
3. **P03.** Quando quiser, peça o refinamento.

## 7. Atualização de 2026-12-06: integração e limpeza executadas

As seções acima ficam como foram escritas, antes das duas decisões.

**Integração do PR #3** (decisão às 11:09:43):
- confirmei que `origin/main` estava no head esperado `183a825`, que ele é ancestral de `a8404d6` e que o check do head do PR estava verde (run 47658822309);
- fiz `git push origin a8404d6…:refs/heads/main`, sem force;
- o PR #3 foi marcado como merged às 11:10:07;
- o check do push em `main` passou (run 47659214437);
- `main` = `a8404d6`.

Evidência: `remote/02-pr3-integration.log`.

**Limpeza** (decisão às 11:09:45, "Executar sem apagar branches"). Cada pré-condição foi conferida antes da remoção. Log: `cleanup/02-cleanup-execution.log`.

| # | Objeto | Resultado |
| --- | --- | --- |
| L1 | worktree `/home/user/rdv2-p01-baseline` | removido. O link `artifacts/private` foi desfeito antes; o diretório privado real continua com os mesmos 45 arquivos e a CA. |
| L2 | worktree `/tmp/p02a-helper` | removido. O branch local e o remoto ficam. |
| L3–L8 | `/tmp/rdv2-p02a-mutation-dMLZ`, `/tmp/rdv2-p02a-w01-lLAf`, `/tmp/formtest`, `/tmp/c1tree`, `/tmp/c2tree`, `/tmp/c11` | removidos. Antes, conferi que o driver do C11 é idêntico ao da evidência. |
| L9 | `tests/e2e/test-results/` | removido |
| L10 | branches `feat/rdv2-ws-p02-identity-authorization` e `fix/rdv2-ws-p02-a-closeout-corrections` | mantidos, conforme a decisão |
| N1 | worktree `/tmp/rdv2-closeout-helper` | removido. O branch local e o remoto ficam. |
| N2 | rascunhos listados | removidos |

O `du` estimava cerca de 1,9 GB nos worktrees. O `df` não mostrou diferença visível na casa dos GB, provavelmente porque o `node_modules` do pnpm usa hard links para o store compartilhado. Ficaram de fora, por não estarem na lista: `/tmp/pr-patch.json` e os dois logs desta etapa, já copiados para a evidência. Volumes, imagens, evidência, material privado e todos os branches continuam.

