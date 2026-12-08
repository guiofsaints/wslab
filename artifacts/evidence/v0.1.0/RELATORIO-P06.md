# Relatório RDV2-WS-P06 — Aceitação local completa e ciclo de vida efêmero

Data: 2026-12-08 (horário de Brasília, -03:00); atualizado no mesmo dia depois da integração (§9). Prompt: RDV2-WS-P06 rev 1.0. Repositório privado <https://github.com/guiofsaints/rdv2-lab> (`github:1485075807`). Este relatório é para o Gui, em pt-BR; comandos, caminhos, identificadores e logs ficam como estão. A documentação técnica está em inglês no repositório.

## 1. Resultado e estado real

**Estado do P06: `verified` no escopo local (atualizado em 2026-12-08, depois da integração; detalhes em §9).** Você autorizou a integração, o PR #12 entrou em `main` (`e34ea63`) e as observações da `main` genuína passaram em `e34ea63` (P06-PI-01..07, 7/7). Com isso fecham a parte main de A03 e A14, A21–A23 e A26. Dois defeitos do harness achados depois da integração (os runners de expiração do LC-10 não eram parados, e o check de descarte falhava numa execução parcial) estão corrigidos na branch `fix/rdv2-ws-p06-expiry-runner-and-main-evidence`, que aguarda a sua autorização de integração. O texto abaixo descreve o estado antes da integração e fica como histórico, com as correções marcadas.

*Estado antes da integração (histórico):* `implemented`, não `verified`. Todos os gates locais P06-A01..A26 passaram na fonte congelada `064735e`: execução final fresh `run-20261208T194000Z-fresh` (44 checks), execução final retained `run-20261208T204842Z-retained` (17 checks), `make check` completo hospedado e os drills fora do harness. O P06 só pode virar `verified` depois de uma integração autorizada em `main`. A partir dela é preciso observar a `main` genuína: a parte main de P06-A03 e A14, A21–A23 e o fechamento de A26 (prompt §7.1). Até lá, toda observação de staging/main vem de um clone descartável (escopo `p06fx`, chave `github:0`), cuja `main` nunca é a `main` do RDV2. Isso é **evidência de máquina de fixture**, não aceitação da `main` real.

| Gate | Estado | Evidência principal |
| --- | --- | --- |
| A01 | passou | `make check` completo hospedado em `064735e` ([run 48139723382](https://github.com/guiofsaints/rdv2-lab/actions/runs/48139723382)): exit 0, `0 issues.` duas vezes, `No vulnerabilities found.`, `check: OK` |
| A02 | passou | FR-01/FR-02 (storage ausente confirmado por inspeção bem-sucedida) e RT-01; regressão `a02-fresh-snapshot/` |
| A03 | passou; staging e main genuínas realizadas em `e34ea63` | RT-02, realizações dos cenários LC e CD, testes Go; PI-03, PI-05 |
| A04–A13 | passaram | IS-01..07, LC-01..13 |
| A14 | passou; teardown da `main` genuína recusado antes de mutação | LC-11, LC-12, CD-07; PI-07 |
| A15–A17 | passaram | SU-01..06, RT-04, IS-06 |
| A18–A20 | passaram | RC-01..07 nas duas execuções finais |
| A21–A23 | passaram; candidato da `main` genuína `local-d04ea03cc35c` em staging, aceito e promovido | CD-01..06; PI-01..06 |
| A24 | passou | `make check-deployment` (preview, staging e main: 11 objetos cada, `deployable: false`) e testes de render/mutação |
| A25 | passou | onboarding de clone limpo e drill de extensão (`onboarding/`, `extension-drill/`) |
| A26 | passou; fechado pelas observações pós-integração em `e34ea63` | `run-20261208T194000Z-fresh` e `run-20261208T204842Z-retained` em `064735e` |

## 2. Identidades, CI, releases e alcance da equivalência

| Item | Valor |
| --- | --- |
| Baseline (`main`) | `07b0c4a463663b00103feab64f0ce59ec910e685` |
| Branch | `feat/rdv2-ws-p06-local-acceptance-lifecycle` (publicada, sem force-push) |
| Fonte testada final (código) | `064735ecb5a38b4f07c5606f6acfc3ad8c1135f8` |
| Head do PR | `e34ea638c03026c84cc73be8dffe7c110c4b7f2b`: o commit de documentação e evidência sobre `064735e` ([PR #12](https://github.com/guiofsaints/rdv2-lab/pull/12)) |
| Integrado em `main` | `e34ea63` por fast-forward `07b0c4a..e34ea63`, sem force; PR #12 merged em 2026-12-08 18:45:31 -03:00; check de push [48168792293](https://github.com/guiofsaints/rdv2-lab/actions/runs/48168792293) verde (antes da integração: nada) |

**Equivalência de fonte.** O head do PR é `064735e` mais um commit que só altera documentação (`docs/`, README, ROADMAP, CHANGELOG) e evidência (`artifacts/evidence/`). Como `docs/` e o CHANGELOG entram no digest de conteúdo do build, o release ID do head do PR é diferente do release testado (`local-5eddcefb7d89`), mesmo com o mesmo código. A alegação de equivalência vale só para isso: mesmo código Go, TypeScript, shell, contratos e harness. O `make check` completo do head do PR passou ([run 48160245189](https://github.com/guiofsaints/rdv2-lab/actions/runs/48160245189)).

**Execuções de CI (`make check` completo, runner hospedado via branch auxiliar `ci/rdv2-ws-p06-source-check`).**

| Fonte | Resultado | Run |
| --- | --- | --- |
| `9704172` | falhou: errcheck/QF1001, Prettier e testes de lifecycle em runner não-root | [48099686059](https://github.com/guiofsaints/rdv2-lab/actions/runs/48099686059) |
| `2e2238a` | passou | [48110072372](https://github.com/guiofsaints/rdv2-lab/actions/runs/48110072372) |
| `cd1f465` | passou | [48127646195](https://github.com/guiofsaints/rdv2-lab/actions/runs/48127646195) |
| `064735e` (fonte final) | passou | [48139723382](https://github.com/guiofsaints/rdv2-lab/actions/runs/48139723382) |
| `e34ea63` (head do PR #12, hoje `main`) | passou | [48160245189](https://github.com/guiofsaints/rdv2-lab/actions/runs/48160245189) |

**Releases e artefatos (IDs de imagem locais, não digests de registry; nada foi publicado).**

| Item | Release | Fonte | Observação |
| --- | --- | --- | --- |
| A (`pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4`, incarnation 4) | `local-5eddcefb7d89` | `064735e`, limpa, 429 entradas | api `sha256:15d9f1ff…`, web `sha256:09049994…`, entry `sha256:e8afdc4a…`, worker/dispatcher `sha256:3ce70c3c…` |
| B (`pv-feat-rdv2-ws-p06-peer-preview-787f6682dc`, incarnation 4, geração 2) | `local-dfdf0cb33af3` | branch local do peer: `064735e` + marcador `ffae71f` + commit do harness `7dcdd98` | reconstruída no próprio checkout para IS-07 |
| `local-p05-verify` (retained) | antes `local-b359bc9a820e` (`07b0c4a`), depois `local-5eddcefb7d89` | atualizado por `make up` | 84 fatos comparados antes e depois (schema, ownership, 9 execuções terminais, usuários de identidade, histórico de workflow fechado, decisões, follow-ups, uso, contatos e memberships por digest), 0 perdidos ou alterados; volumes com a mesma data de criação; smoke e uma jornada MCP nova passaram (RT-01..04) |
| Candidato da fixture r1 (main da fixture `11605ec`) | `local-3fa4bf960773` | `github:0`, `refs/heads/main`, limpa | layout OCI de 5 componentes; api: índice `sha256:803f4fd2…`, manifesto `sha256:3621090f…`, config `sha256:0f73b7ee…`; a main da fixture rodou exatamente essas imagens |
| Candidato da fixture r0 (`75e0132`) | `local-ac14e6f20ac8` | `github:0` | depois retido como candidato de rollback e revogado |
| Candidato da `main` genuína (pós-integração) | `local-d04ea03cc35c` | `e34ea63`, `refs/heads/main`, `github:1485075807`, limpa, 429 entradas | api `sha256:fcf8b469…`, web `sha256:fd85baac…`, entry `sha256:048284d5…`, worker/dispatcher `sha256:3af1f160…`; roda na `main` local (geração 1) |

Os IDs completos estão em `artifacts/private/build/releases/<release>.env` (local) e nos arquivos `candidate/*.json` e `candidate/main-images-r1.txt` da execução fresh.

## 3. Decisões implementadas, arquivos e ADRs, fresh versus retained, comandos

**Decisões e onde estão.**

- Ciclo de vida local por eventos confiáveis `rdv2.lifecycle-event/v1` (open, push, close, merge, branch_delete, reopen, candidate, dispose, promote, expire). O ledger fica em `artifacts/private/lifecycle/`, serializado por flock, com uma realização imutável por geração, expiração persistida, teardown guardado (plano somente leitura, export validado, checagem de dono exata), evidência retida e admissão finita. Código: `internal/platform/lifecycle`, `internal/platform/environment`, `ops/rdv2ctl`, `ops/rdv2.sh`. ADR-0013 emenda A3.
- Seletor de acesso único `rdv2-access` em `127.0.0.1:8443`, com passthrough TLS para o entry do ambiente escolhido. Nenhum ambiente publica porta própria.
- Backup local coordenado (writers parados, `pg_stat_activity` vazio) e restauração isolada com verificação. ADR-0010 emenda A3.
- Render offline e validação dos manifests de deployment, um candidato local verificado (layout OCI), elegibilidade de promoção e rollback. ADR-0009 emenda A4. Código: `internal/platform/deployment`.
- Harness único `ops/evidence/p06-evidence.sh` (`make test-local-acceptance MODE=fresh|retained`), com fixture isolada e descarte planejado (`--dispose`).
- Correções que as execuções finais revelaram:
  - `4a30fc3`: testes de lifecycle como não-root, lint e Prettier.
  - `17f3e7b`: tags de release no daemon Docker compartilhado entre checkouts, descarte da fixture e execução conhecida antes do backup.
  - `cd1f465`: teardown sem as tags de release.
  - `064735e`: um rebuild de uma release retida agora a reutiliza. O BuildKit anexa uma atestação de proveniência SLSA (invocationId e horários) ao índice de cada imagem, então rebuild do mesmo conteúdo gera outro ID de imagem, mesmo com manifesto de plataforma idêntico. Isso foi confirmado comparando os índices exportados.
- Documentos atualizados: README, ROADMAP, CHANGELOG, `docs/engineering/local-foundation.md`, `docs/engineering/agent-harness.md`, playbooks `release-recovery` e `capability-api-mcp`, `docs/platform/release-and-recovery.md`, `docs/operations/runbooks.md`, ADRs 0009/0010/0013 e o índice de ADRs, `docs/delivery/{acceptance,traceability,implementation-plan}.md`, `docs/execution/{status,evidence-index}.md`.

**Fresh versus retained.**

- Fresh `run-20261208T194000Z-fresh`: A e B são criados a partir de storage que uma inspeção bem-sucedida encontrou ausente. Depois rodam todos os cenários (recovery, isolation, build-selection, suites, candidate, lifecycle, main-protection) e o descarte planejado da fixture.
- Retained `run-20261208T204842Z-retained`: o registro legado `local-p05-verify` foi criado pela implementação de `07b0c4a` (release `local-b359bc9a820e`, schema 8) e tem execuções em espera e terminais. Ele é atualizado pelo caminho suportado (`make build` e `make up`), e dados, segredos, volumes, identidade e histórico de workflow são comparados antes e depois. Em seguida rodam recovery e isolation nos A e B da fresh.

**Como repetir.**

```bash
# pré-requisitos: make doctor, make bootstrap, make trust; A e B ausentes ou apagados
make env-teardown-plan ENV=<id>; make env-teardown ENV=<id> REASON="<motivo>"
RDV2_P06_B_CHECKOUT=<worktree do peer> ops/evidence/p06-evidence.sh --fresh --dispose
RDV2_P06_RETAINED=local-p05-verify RDV2_P06_BASELINE_CHECKOUT=<worktree em 07b0c4a> \
  RDV2_P06_A=<A da fresh> RDV2_P06_B=<B da fresh> ops/evidence/p06-evidence.sh --retained
ops/evidence/p06-evidence.sh --self-test
```

`make test-local-acceptance MODE=fresh|retained` chama o mesmo harness sem `--dispose`. A fonte precisa estar limpa e congelada: exit 97 se estiver suja, 98 se mudar durante a execução.

## 4. Isolamento A/B, preservação de main, ciclo de vida e resíduos

Na fresh `run-20261208T194000Z-fresh` e, para IS-01..06, também na retained `run-20261208T204842Z-retained`:

- **A/B concorrentes** (A `pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4`, B `pv-feat-rdv2-ws-p06-peer-preview-787f6682dc`).
  - IS-01: os dois rodam ao mesmo tempo. O acesso A→B→A serve a identidade e a release de cada runtime, sem reiniciar nenhum.
  - IS-02: em cada runtime, a jornada de follow-up completa uma única vez, e as negações por tenant, ação, registro e campo valem, inclusive com conexão em pool.
  - IS-03: tokens de A são recusados por B e vice-versa (HTTP e MCP `tools/list`).
  - IS-04: o engine e as ferramentas de A não alcançam o engine de B; o namespace e o workflow de B são desconhecidos para A.
  - IS-05: tokens de dono, volumes, credenciais e portas separados; `migrate` e `seed` recusam alvos gerenciados.
  - IS-06: cada execução sentinela aparece só no Tempo e no Loki do próprio ambiente, e as métricas trazem só o próprio namespace e release.
  - IS-07: depois que B é reconstruído no próprio checkout, A mantém release, imagens, realização e dados.
- **Suítes existentes em A** (SU-01..06): smoke em A e B, e2e com navegador real, cliente MCP real, regressões de workflow, Maestro e observabilidade, sem skips indevidos. Os dois testes e2e de execução aberta conduzidos por MCP foram pulados por design e rodaram na suíte MCP.
- **Ciclo de vida** (ambiente C da fixture):
  - LC-01: create interrompido retoma do passo persistido, sem segundo create.
  - LC-02: um checkout concorrente não adota nem altera C.
  - LC-03/04: o push leva C à geração 2, o duplicado não tem efeito e a geração obsoleta é rejeitada; a nova release passa pelo entry selecionado.
  - LC-05: uma falha de export bloqueia o teardown antes de apagar.
  - LC-06: o close drena, exporta e apaga só os recursos de C, com manifesto de evidência retido.
  - LC-07: push tardio é recusado; o reopen cria a incarnation 2 com novo token de dono.
  - LC-08/09: uma deleção parcial termina em `teardown_blocked` com resíduos registrados, sem tocar o obstáculo sem dono; a retomada completa sem resíduo.
  - LC-10: TTL curto expira uma única vez por um runner de expiração reiniciado. *Correção:* o harness não parava esses runners (o PID guardado era o do subshell, não o da sessão do runner). Eles continuaram em loop sobre o ledger da fixture já removida até o contêiner parar, sem alcançar nenhum outro ledger, e o veredito continua válido. Detalhes e correção em §9.
  - LC-11: o teardown recusa main, ambientes sem dono e ambientes `local`.
  - LC-12: nenhum ambiente, volume ou registro real mudou.
  - LC-13: branch_delete depois do teardown não tem efeito, e os tombstones ficam por incarnation.
  - LC-14: a admissão é finita (exit 75).
- **Preservação de main** (CD-07): a main da fixture manteve release, dados e saúde depois de close e expiração de preview, de limpeza recusada e do descarte de staging. A `main` real não existe como ambiente local, e nenhum ambiente real foi tocado (LC-12).
- **Resíduos**:
  - FX-01: o descarte planejado apagou cada ambiente da fixture pelo seu ledger, removeu só objetos `rdv2-p06fx--`, não deixou nenhum e não removeu imagem; os clones da fixture foram removidos.
  - Os teardowns planejados antes das execuções fresh (`pre-fresh-teardown{,-2,-3}/`) removeram 16 recursos por ambiente, sem resíduo.
  - Ambientes que ficavam rodando antes da integração: A e B (ativos, incarnation 4, criados pela fresh final), `local-p05-verify` (atualizado para `local-5eddcefb7d89`) e o seletor `rdv2-access`, que apontava para A. Nenhum objeto `rdv2-p06fx--` ficou no daemon. O estado atual está em §9.

## 5. Backup, restauração e proteção da fonte

- **Backup** (RC-01, `bk-20261208T194749Z` de A; release `local-5eddcefb7d89`):
  - Quiescência verificada: writers parados (entry, web, api, dispatcher, worker, keycloak, temporal) e `pg_stat_activity` vazio.
  - Quatro dumps: `rdv2_app` e `rdv2_identity` no PostgreSQL 18.7, e as bases do Temporal no PostgreSQL 16.16. Manifesto completo com sha256 e tamanho de cada arquivo; o estado anterior dos serviços foi restaurado.
- **Falhas controladas**:
  - RC-02: um dump que falha não publica manifesto e restaura o estado anterior.
  - RC-03: se o processo morre depois da quiescência, o registro durável é recuperado antes de outro backup, e o ciclo de vida é recusado nesse intervalo.
- **Restauração isolada** (RC-04): o alvo `rst-20261208-195041-d13588` reproduz bases, roles, ownership, registros e o histórico e a visibilidade do Temporal do backup (workflow de follow-up `COMPLETED`, 58 eventos de histórico e 1 linha de visibilidade; diff esperado × observado vazio).
  - RC-05: backups incompletos, corrompidos, ausentes ou de outro dono são recusados, e um alvo existente também.
  - RC-06: o descarte do alvo removeu só recursos registrados, sem resíduo nem volume novo; o registro continua legível.
- **Proteção da fonte** (RC-07): dados e estado dos serviços da fonte e do peer não mudam com backup e restore. Na retained, o mesmo vale para o registro legado (RT-03).
- **Locais privados**, fora do Git e da evidência, sem valores secretos neste relatório:
  - `artifacts/private/backups/<env>/<backup>/` (dumps e manifesto);
  - `artifacts/private/restores/` (registros de restauração);
  - `artifacts/private/lifecycle/maintenance/` (registro durável do backup);
  - `artifacts/private/lifecycle/retained/<env>/i<n>/` (export validado do teardown);
  - `artifacts/private/environments/<env>/secrets/` (segredos gerados).

  A evidência commitada guarda só manifestos, digests, contagens e logs saneados.

## 6. Candidato, staging, promoção e manifests

- **Candidato** (CD-01): fonte limpa da main da fixture e 5 componentes (o dispatcher usa a imagem do worker). Os digests do layout OCI foram verificados contra as imagens vinculadas, e o candidato nunca é recriado: release `local-3fa4bf960773` da main da fixture `11605ec`; `candidate/r1-candidate.json`.
- CD-02: `PUBLICATION_READY=1` rejeita o descritor de candidato local. Nada é publicado.
- **Staging efêmera** (CD-03): rodou as imagens do candidato, passou no aceite (retido) e foi descartada; o candidato continua legível.
- **Promoção**:
  - CD-04: a promoção é recusada sem aceite, para fonte divergente e para artefato adulterado ou ausente.
  - CD-05: a main da fixture roda exatamente os artefatos do candidato em staging, sem rebuild, na geração 2, e mantém dados e storage.
- **Rollback** (CD-06): o candidato de rollback é retido, depois revogado e recusado. Aceite falho e downgrade de schema são inelegíveis, e a main não muda.
- **Limite**: tudo isso é máquina de fixture. O candidato derivado da `main` genuína foi construído, testado em staging e promovido depois da integração (§9).
- **Manifests renderizados** (A24): `make check-deployment` validou offline preview, staging e main contra os schemas fixados, com 11 objetos cada. Todos estão como `deployable: false`, com as entradas de nuvem pendentes listadas.
  - Os testes de mutação recusam manifests adulterados.
  - Limites: não há cluster, admission controller, Argo CD nem registry. A validação é de schema e política local, não de aplicação real.

## 7. Onboarding e drill de extensão

- **Onboarding** (clone limpo em `9704172`, ambiente `local-dev`): um agente sem contexto seguiu só o README e `docs/`. Bootstrap, build, up, seed, smoke, integration, entry, e2e (32 passaram, 5 pulados por design) e MCP (12 testes de topo) passaram em cerca de 18 minutos, com caches quentes. Achados:
  - F1, F2 (lint e Prettier): corrigidos em `4a30fc3`.
  - F3: o `govulncheck` não alcança `vuln.go.dev` pelo proxy do sandbox; por isso o `make check` completo roda no runner hospedado.
  - D1–D4 e W1 (documentação): corrigidos em `2a31345`.
- **Drill de extensão** (branch local `feat/rdv2-ws-p06-extension-drill`, não publicada): adicionou `GET /api/v1/contacts/{contactId}/card` e a ferramenta MCP `contacts_card` pelo caminho documentado. O caminho foi contrato primeiro, depois um caso de uso compartilhado entre os adapters HTTP e MCP, `make generate`, testes unitários e o teste vivo `TestContactCardExtensionDrill`. O Tempo registrou 14 traces de `GetContactCard`: 8 via MCP e 6 via HTTP, com resultados allowed, not_found e forbidden. Achados E1–E5 corrigidos na documentação (`contracts/check.go`, testes que fixam `tools/list`, README e local-foundation).
- Limite: o drill é evidência e não faz parte da entrega. O patch e o `reproduce.sh` estão em `extension-drill/`.

## 8. Pré-requisitos do P07, integração, limpeza e handoff

**Integração (feita; ver §9).** O PR testado é o [PR #12](https://github.com/guiofsaints/rdv2-lab/pull/12). Depois de uma autorização sua, conforme `.agents/skills/rdv2-repository-workflow/SKILL.md` e o passo 7 do playbook, os passos são:

1. Confirmar o SHA completo do head do PR, que `main` (`07b0c4a`) é ancestral (fast-forward) e o `make check` completo verde para essa fonte.
2. Integrar (rebase-only) e ler de volta o SHA de `main`, o PR como merged e o check de push.
3. Na `main` genuína: build limpo, candidato derivado de `main`, staging efêmera, aceite, promoção dos mesmos artefatos para a `main` local e as observações de P06-A03 (main), A14 (main), A21–A23 e o fechamento de A26.

Só então o P06 pode ser marcado `verified`.

**Pré-requisitos do P07.** Valores externos ausentes estão marcados como ausentes, e as ações de nuvem dependentes continuam bloqueadas.

| Pré-requisito | Estado | Quem/qual insumo resolve |
| --- | --- | --- |
| Projeto de estudo novo: dono, autorização de billing, ID único, região/zona | ausente | Gui: conta de billing autorizada, ID do projeto (nome de exibição `rdv2`), região/zona |
| Credenciais permitidas e acesso privado | ausente | Gui: identidade e método de acesso (sem chave de service account; federação de curta duração) |
| Envelope fixo de cluster, nós e storage e capacidade agregada (main, previews, staging, rollout, restore) | proposto localmente (admissão finita, TTLs da ADR-0013 A3); valores de nuvem ausentes | ADR de capacidade no P07 com aprovação do Gui |
| Reconciliação de versões: PostgreSQL 18.7 (app), PostgreSQL 16.16 (Temporal), Temporal 1.32.2, Keycloak 26.8.2 | versões locais fixadas; serviço gerenciado e isolamento de serviço compartilhado não decididos | ADR do P07 (Cloud SQL ou equivalente, isolamento por ambiente) |
| Registry e retenção de artefatos | ausente (`cloud.registry` pendente nos manifests) | Gui/P07: Artifact Registry e política de retenção |
| Escopo de CI e federação de workload | ausente | P07: provedor OIDC do GitHub e escopo por repositório/branch |
| Entrega de segredos | ausente | P07: Secret Manager e ESO |
| Donos de Argo CD, OpenTofu e KEDA | ausente | P07: definição de dono e estado |
| Proteção de repositório no servidor | indisponível: repo privado no plano free (`rulesets` → 403 "Upgrade to GitHub Pro", branch protection → 403 para a integração); merges só por rebase | Gui: plano/visibilidade ou aceitar proteção só local (hooks e convenções) |
| Escopo e orçamento do modelo live (Vertex) | preservado; P06 usou só o modelo mock determinístico | Gui: modelo, quota e orçamento aprovado |
| Manifests: `cloud.gcpProject`, `cloud.postgresHost`, `cloud.region`, `cloud.registry`, `cloud.scalerPrincipal`, `releaseId`, status de imagens e de registro | pendentes (`deployable: false`) | insumos acima |

**Limpeza.** Nada abaixo foi removido sem a sua aprovação.

*Candidatos descartáveis (precisam da sua aprovação):*

| Caminho ou recurso | Para que serviu | Tamanho aproximado |
| --- | --- | --- |
| `/home/user/rdv2-wip` (branch local `feat/rdv2-ws-p06-docs-wip`) | worktree de edição durante as execuções | 43 MB |
| `/home/user/rdv2-peer` (branch local `feat/rdv2-ws-p06-peer-preview`) | checkout de B; remover só depois do teardown de B | 43 MB |
| `/home/user/rdv2-baseline` (`07b0c4a`) | baseline da execução retained | 38 MB |
| `/tmp/rdv2-ci` e a branch remota `ci/rdv2-ws-p06-source-check` | `make check` hospedado (a deleção remota precisa do Remote Control no C3P0) | 37 MB |
| `/tmp/rdv2-onboarding`, os volumes de `local-dev` e o CA mkcert desse clone nos trust stores | onboarding e drill de extensão (para desfazer o CA: `CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall` dentro do clone) | 751 MB + 160 MB |
| `/tmp/rdv2-p06-fixture/` (clones `run-20261208T141517Z*`, `run-20261208T143823Z*`, `run-20261208T165548Z-fresh-competing`) | fixtures de execuções de desenvolvimento; nenhum objeto no daemon | 236 MB |
| `/tmp/p06-onb-work`, `/tmp/p06-onb-tools`, `/tmp/p06-idx`, `/tmp/p06-docs-dry` | rascunhos do onboarding, da análise do índice de imagem e do teste do script de docs | cerca de 50 MB |
| tags `rdv2-*` das releases de fixture da fresh final (`local-3fa4bf960773`, `local-44ca0c11756f`, `local-ac14e6f20ac8`, `local-c0d68a7edde3`) e `local-d618e5874131` | candidato e ciclo de vida da fixture; *correção:* `local-d618e5874131` não é de fixture, é a geração 1 de B | parte dos 9,2 GB de imagens |
| volumes de `local-p05-fresh` | alvo fresh do P05 (sem contêiner) | 160 MB |

*Precisam ficar:* a evidência commitada; `artifacts/private/` (CA local, segredos dos ambientes em execução, ledger, evidência retida dos teardowns, backups e registros de restauração); as imagens das releases em uso (`local-5eddcefb7d89`, `local-dfdf0cb33af3`, `local-b359bc9a820e`, `local-5a41933b6888`); o cache de build restante (acelera os próximos builds).

*Já feito como parte do teste, com evidência:*
- teardowns planejados de A/B antes de cada fresh (`pre-fresh-teardown{,-2,-3}/`);
- descarte planejado das fixtures (FX-01) e do alvo de restauração (RC-06);
- poda do cache de build e remoção das 109 tags superadas, ambas aprovadas por você (`build-cache-prune/`, `superseded-image-tags/`).

A estimativa de mais de 20 GB que eu dei antes da poda estava errada: ela liberou 0,4 GB, e só depois da remoção das tags a poda liberou mais 4,25 GB.

**Handoff.**

- **Próximo comando exato:** nenhum até a sua decisão sobre a integração. Depois dela, os passos de §7.1 acima, começando pela leitura do SHA do head do PR e do `make check` completo dele.
- **Em execução (antes da integração):** A, B e `local-p05-verify` (10 contêineres cada) e `rdv2-access` em `127.0.0.1:8443`, apontando para A. *Correção:* eu tinha escrito que nenhum processo do harness ficou rodando. Isso estava errado: os dois runners de expiração do LC-10 ficaram rodando (§9).
- **Retido:** volumes de `local-dev` e `local-p05-fresh` (parados), ledger privado e evidência retida, backups `bk-*` e registros de restauração, imagens das releases em uso.
- **Pedidos para você:**
  1. Autorizar ou não a integração do PR em `main`.
  2. Aprovar ou não a limpeza listada acima.
  3. Fornecer os insumos do P07 quando quiser começar.

  Nada de P07, release, tag ou deleção de `main` foi iniciado.

## 9. Integração, observações da `main` genuína e correções do harness (atualização de 2026-12-08)

**Integração.** Você escolheu "Autorizar a integração" no cartão de decisão. Antes do push confirmei:

- `origin/main` em `07b0c4a` é ancestral do head do PR #12, `e34ea638c03026c84cc73be8dffe7c110c4b7f2b` (fast-forward, sem merge commits);
- os checks do head estão verdes: `repository-conventions` e o `make check` completo [48160245189](https://github.com/guiofsaints/rdv2-lab/actions/runs/48160245189);
- a fonte de código testada é `064735e`, e `064735e..e34ea63` só traz documentação e evidência.

O push foi `07b0c4a..e34ea63 -> main`, sem force, e o hook de pre-push validou 116 commits e o CHANGELOG. Na leitura de volta, `main` está em `e34ea63` e o PR #12 aparece como merged às 18:45:31. O check de push [48168792293](https://github.com/guiofsaints/rdv2-lab/actions/runs/48168792293) passou. Evidência: `RDV2-WS-P06/integration/`.

**Observações da `main` genuína (§7.1): PASS 7/7**, das 18:52 às 18:57, em `main` = `e34ea63`, com chave `github:1485075807` e sem fixture. Evidência: `RDV2-WS-P06/post-integration/` (procedimento `genuine-main.sh`).

| Check | Resultado |
| --- | --- |
| PI-01 | Build limpo de `refs/heads/main` vira o candidato `local-d04ea03cc35c`: 5 componentes, layout OCI, `publishable: false`. Um segundo `candidate create` é recusado. |
| PI-02 | `PUBLICATION_READY=1` recusa o descritor do candidato local. |
| PI-03 | A staging efêmera `stg-e34ea638c030` rodou as imagens do candidato, passou no smoke e no aceite (retido) e foi descartada com evidência retida. O candidato continua verificável. |
| PI-04 | A promoção é recusada (exit 4, nada criado) sem aceite, para a fonte divergente `07b0c4a` e com um byte de artefato alterado ou ausente. Depois de restaurar o blob, o candidato verifica de novo. |
| PI-05 | A `main` local genuína (kind `main`, alvo `local`, geração 1) roda exatamente as imagens da staging. `/version` mostra `local-d04ea03cc35c` e `e34ea63`. |
| PI-06 | O candidato promovido é elegível. Cópias com aceite falho ou com downgrade de schema não são. |
| PI-07 | `env-teardown-plan` e `env-teardown` da `main` são recusados antes de qualquer mutação. Um evento `close` apagou o preview B sem resíduo. A `main` manteve release, dados, realm, volumes e saúde (`make smoke`). |

Limite: a `main` não existia antes, então a promoção a criou. A preservação de dados numa segunda promoção de uma `main` já existente continua como evidência de fixture (CD-05).

A primeira tentativa, às 18:49, parou no `make build`: o daemon Docker tinha caído junto com um reinício do contêiner do agente, e nada do ciclo de vida foi tocado. Reiniciei o daemon, subi de novo os PostgreSQL parados de A, B e `local-p05-verify` com `compose start` e rodei de novo. Os dois registros estão em `post-integration/attempt-1-docker-down/` e `post-integration/host-restart/`.

**Defeitos do harness: runners de expiração e descarte em execução parcial.** Depois da integração, os logs `expiry-runner-*.log` da fresh final continuavam crescendo. O LC-10 iniciava os runners por um subshell da fixture, e o `kill` do grupo atingia só esse subshell. Por isso os dois runners de cada execução de lifecycle ficaram em loop, com `open artifacts/private/lifecycle/ledger.lock: no such file or directory`, até o contêiner parar. Como o diretório de trabalho deles era a fixture removida e os caminhos são relativos, não alcançavam nenhum outro ledger. A expiração aconteceu uma única vez e os vereditos continuam válidos. A evidência commitada em `main` ficou como estava; as cópias crescidas e os diffs estão em `RDV2-WS-P06/expiry-runner-leak/`.

A correção é o commit `819dfe8` na branch `fix/rdv2-ws-p06-expiry-runner-and-main-evidence`. Cada runner agora faz `exec setsid` no próprio job em segundo plano, então o PID guardado é o líder da sessão. O harness encerra essa sessão, espera até não sobrar processo dela, e o LC-10 exige o registro "stopped" dos dois runners.

A primeira verificação (`run-20261208T215739Z-development`, cenário lifecycle mais o descarte planejado) passou LC-01..14, com os dois runners parados, mas falhou no P06-FX-01. Esse check exigia pelo menos um objeto removido do daemon, e numa execução só de lifecycle o próprio cenário já apaga o único ambiente da fixture, então o descarte correto não tinha nada a remover. Corrigi em `711deb8`: a remoção vazia só é aceita quando nenhum ambiente da fixture ficou para descartar, e o resto do check não mudou. A execução direcionada `run-20261208T220917Z-development` em `711deb8` deu PASS 15/15 (execução parcial), com os dois runners registrados como parados e ausentes no `pgrep` depois da execução.

**Estado atual e handoff.**

- **Em execução:** a `main` local genuína (`rdv2-main`, `local-d04ea03cc35c`), o preview A (`local-5eddcefb7d89`) e `local-p05-verify` (`local-5eddcefb7d89`). O `rdv2-access` em `127.0.0.1:8443` aponta para a `main`. B foi apagado pelo PI-07, com evidência retida em `artifacts/private/lifecycle/retained/`. As fixtures das duas execuções direcionadas foram descartadas, e nenhum processo do harness ficou rodando (verificado com `pgrep`).
- **Branch para integrar:** `fix/rdv2-ws-p06-expiry-runner-and-main-evidence`. Ela traz as correções `819dfe8` e `711deb8`, esta evidência e a documentação (status `verified`, gates, ADRs, índice de evidência e este relatório).
- **Limpeza:** a lista de §8 continua válida, com estes ajustes:
  - B foi apagado, então `/home/user/rdv2-peer` e a branch local `feat/rdv2-ws-p06-peer-preview` já podem sair;
  - as releases de B (`local-d618e5874131` e `local-dfdf0cb33af3`) e as de fixture das execuções direcionadas (`local-6bde0a82ee5a`, `local-09129704f2ea`, `local-bba51b226224` e `local-df87ecbe4cd5`) não estão mais vinculadas a nenhum ambiente;
  - `/home/user/rdv2-fix` entra na lista depois da integração;
  - a branch remota `feat/rdv2-ws-p06-local-acceptance-lifecycle`, já integrada, também entra.

  Nada foi removido.
- **Pedidos para você:**
  1. Autorizar ou não a integração da branch `fix/rdv2-ws-p06-expiry-runner-and-main-evidence` em `main`.
  2. Aprovar ou não a limpeza.
  3. Fornecer os insumos do P07 quando quiser começar.

  Nada de P07, release, tag ou deleção de `main` foi iniciado.
