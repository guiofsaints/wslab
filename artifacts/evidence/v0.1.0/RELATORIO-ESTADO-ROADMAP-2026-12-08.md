# Relatório do estado do roadmap — RDV2 v0.1.0 (`rdv2-lab`)

Data: 2026-12-08, 19:50 (horário de Brasília, -03:00). Pedido do Gui: "atualize as docs e gere um relatorio do estado atual do roadmap". Este relatório é para o Gui, em pt-BR; comandos, caminhos e identificadores ficam como estão. A referência é o [ROADMAP](../../../ROADMAP.md), com o estado em [status](../../../docs/execution/status.md), a [matriz de aceitação](../../../docs/delivery/acceptance.md) e o [índice de evidência](../../../docs/execution/evidence-index.md).

## 1. Resumo

- **A fase local do roadmap está concluída.** As seis primeiras etapas (P01–P06) estão `verified` no escopo local e integradas em `main` (`cd22c8f`). Com isso o gate de aceitação local (ROADMAP §3.1) foi atingido.
- **A fase de nuvem não começou.** P07 (fundação GCP privada e esteira de release) e P08 (ciclo remoto, promoção e aceitação da v0.1.0) estão `planned`. O P07 depende dos insumos da seção 6, que só você pode fornecer.
- **A v0.1.0 não está concluída.** Nenhuma linha obrigatória da matriz do marco está `verified`, porque todas pedem também evidência remota (GCP, Vertex live, KEDA, Argo CD). Nada está `blocked`: o próximo passo espera os seus insumos, não uma falha.
- Tudo até aqui usou só o modelo determinístico `mock`, Docker local e GitHub Actions. Não houve custo de GCP nem de inferência.

## 2. Identificadores e acesso

| Item | Valor |
| --- | --- |
| Repositório | <https://github.com/guiofsaints/rdv2-lab> (privado, `github:1485075807`) |
| `main` | `cd22c8f0905085bfe02ac777824ce8e977e1d119`. Histórico linear, só fast-forward; o remoto tem só a `main`. |
| PRs integrados | #1–#4 (P01/P02), #5 (P03), #6–#7 (P04), #8–#10 (P05), #11 (relatório final do P05), #12–#13 (P06) |
| Última integração | PR #13, merged 2026-12-08 19:36 (-03:00). Check de push [48178164408](https://github.com/guiofsaints/rdv2-lab/actions/runs/48178164408) verde; `make check` completo em [48176099297](https://github.com/guiofsaints/rdv2-lab/actions/runs/48176099297) (head) e [48175846276](https://github.com/guiofsaints/rdv2-lab/actions/runs/48175846276) (`711deb8`). |
| Release da `main` local | `local-d04ea03cc35c`, de `e34ea63`. São IDs de imagem locais, nada foi publicado em registry; o código é igual ao de `cd22c8f`, que só acrescentou correções do harness de evidência e documentação. |
| Projeto GCP | não existe (P07) |
| Acesso local | `https://localhost:8443` pelo seletor `rdv2-access`, que hoje aponta para a `main` local. Login real no Keycloak do ambiente. O Grafana da `main` está em `127.0.0.1:3304`. Trocar de ambiente: `make access ENV=<id>`. |

## 3. Estado por etapa

| Etapa | Escopo | Estado | Integração |
| --- | --- | --- | --- |
| P01 | Fundação local executável e contrato de ambiente | `verified` (2026-12-05) | `304864c` |
| P02 (+ P02-A, closeout) | Identidade, autorização e primeira capacidade | `verified`. O enforcement server-side das convenções (parte de A03) está `deferred` por decisão sua (GitHub Pro depois). | PRs #1–#4 |
| P03 | MCP real e contratos API/edge | `verified` no escopo local | PR #5 |
| P04 | Jornada durável (Temporal, outbox, aprovação humana) | `verified` no escopo local, depois das correções do PR #6 | PRs #6–#7 |
| P05 | Maestro limitado, OTel/LGTM, auditoria e uso | `verified` no escopo local, depois das correções e da revisão do PR #10 | PRs #8–#10 |
| P06 | Aceitação local completa e ciclo de vida efêmero | `verified` no escopo local (2026-12-08). Inclui as observações da `main` genuína e duas correções do harness. | PRs #12–#13 |
| P07 | Fundação GCP privada e esteira de release | `planned`; espera os insumos da seção 6 | — |
| P08 | Ciclo remoto, promoção e aceitação da v0.1.0 | `planned`; depende do P07 | — |

**O que o P06 fechou** (detalhes no [relatório do P06](RELATORIO-P06.md)):

- **Execuções finais.** A fresh deu 44/44 e a retained deu 17/17, na fonte `064735e`.
- **Ciclo de vida efêmero completo.** Criar, atualizar, expirar, fechar e reabrir ambientes de preview a partir de eventos. O teardown é guardado e a evidência fica retida.
- **Dois ambientes isolados.** Os previews A/B rodam lado a lado, isolados em identidade, dados, workflow, storage e telemetria.
- **Backup e restauração.** O backup é coordenado, e a restauração isolada é verificada, incluindo o histórico do Temporal.
- **Candidato, staging e `main`.** Um candidato local verificado passa por uma staging efêmera e é promovido com os mesmos artefatos para a `main` local genuína, que fica protegida contra teardown.
- **Manifests.** Os manifests de preview, staging e `main` são renderizados e validados offline.
- **Onboarding.** O onboarding foi refeito do zero, com um drill de extensão de capacidade.

## 4. Gates do roadmap

**Gates de fase (ROADMAP §3.1):**

| Gate | Estado |
| --- | --- |
| Fundação (P01) | atingido |
| Aceitação local (P06) | atingido em 2026-12-08. Libera o início do P07; criar o projeto e provisionar recursos pagos continua dependendo da sua aprovação. |
| Fundação de nuvem (P07) | não iniciado |
| Release (P08) | não iniciado. Só ele fecha e tagueia a v0.1.0. |

**Critérios WS-A (ROADMAP §8).** A aceitação local exige as partes locais de WS-A01–A10, A12 e A13; elas passaram com os gates P01–P06.

| ID | Parte local | Parte remota pendente (dona) |
| --- | --- | --- |
| WS-A01 | onboarding reproduzível, versões fixadas, imagens de produção, TLS confiável, live/ready/version e recuperação da queda do banco (P01, P06) | — |
| WS-A02 | contrato HTTP canônico e geração sem drift (P01–P03) | — |
| WS-A03 | PKCE real e negativas de ambiente, tenant, ação, registro e campo, com A/B isolados (P02, P06) | E2E remoto (P08) |
| WS-A04 | MCP real, paridade HTTP/MCP e autoaprovação negada (P03–P06) | MCP remoto (P08) |
| WS-A05 | jornada durável e casos de reinício, duplicidade e revogação (P04–P06) | jornada remota (P08) |
| WS-A06 | reservas e limites do Maestro, só com `mock` (P04–P06) | limite live e Vertex (P08) |
| WS-A07 | telemetria correlacionada por ambiente e release; auditoria e uso sobrevivem à queda do coletor (P01–P06) | telemetria remota (P08) |
| WS-A08 | dois previews isolados, close/expiry, recuperação de falha parcial, `main` intacta (P06) | ciclo remoto com Argo CD (P07–P08) |
| WS-A09 | staging efêmera de candidato da `main` e promoção dos mesmos artefatos para a `main` local (P06) | digests de registry, GC e `production` (P07–P08) |
| WS-A10 | estratégias validadas nos manifests renderizados (P06) | RollingUpdate/Recreate reais, rollout falho e rollback GitOps (P08) |
| WS-A11 | — | projeto GCP, capacidade, identidades, Vertex live, KEDA (P07–P08) |
| WS-A12 | backup coordenado e restauração isolada do inventário real (P06) | restauração remota (P08) |
| WS-A13 | caminho de extensão, status, ADRs e handoff local (P01–P06) | inventário de custo e handoff final (P08) |

**Matriz obrigatória do marco** (`docs/delivery/acceptance.md`). As contribuições locais estão registradas, mas nenhuma linha virou `verified`, porque todas pedem evidência remota:

- **Com contribuição local:** DX-01..03 e DOC-01 (harness, subida reproduzível, onboarding, extensão, handoff); SEC-01..03, WS-01, WS-02 e MCP-01 (autenticação real, política, aprovação e jornada HTTP/MCP locais); RUN-01..03 e AI-02 (durabilidade, timers, deduplicação, execução limitada com `mock`); OBS-01..03 e FIN-02 (observabilidade e contabilidade local, sem uso live); REC-01 (restauração lógica local).
- **Só preparação local:** REL-01, REL-02 e LIFE-01 (candidato, configuração e propriedade locais; sem registry, GitOps, rollback remoto nem destruição do projeto).
- **Sem evidência ainda:** PLT-01..05, AI-01 (Vertex live), SCL-01 (KEDA) e FIN-01 (custo de nuvem).

## 5. Próxima etapa: o que o P07 faz

O P07 resolve o projeto de estudo exato e prepara a plataforma, sem alegar aceitação da aplicação:

- OpenTofu com envelope GKE fixo;
- Artifact Registry e federação de identidade para o CI;
- Secret Manager e ESO;
- definições de ambiente e promoção no Argo CD;
- imagens imutáveis publicadas, com digests e proveniência;
- admissão de capacidade e de rollout.

O P08 então exercita o ciclo remoto inteiro e fecha a v0.1.0.

## 6. Insumos que faltam para o P07

Valores ausentes ficam como ausentes; nada de nuvem começa sem eles.

| Insumo | Estado | Quem resolve |
| --- | --- | --- |
| Projeto de estudo novo: dono, autorização de billing, ID único (nome de exibição `rdv2`), região/zona | ausente | você |
| Identidade e método de acesso, sem chave de service account (federação de curta duração) | ausente | você |
| Envelope fixo de cluster, nós e storage e capacidade agregada (main, previews, staging, rollout, restore) | proposto só localmente (admissão finita, TTLs da ADR-0013 A3) | ADR de capacidade no P07, com sua aprovação |
| Serviços gerenciados e isolamento: PostgreSQL 18.7 (app), 16.16 (Temporal), Temporal 1.32.2, Keycloak 26.8.2 | versões locais fixadas; serviço gerenciado não decidido | ADR do P07 |
| Registry e retenção de artefatos | ausente | você/P07 |
| Federação do CI (OIDC do GitHub) por repositório/branch | ausente | P07 |
| Entrega de segredos (Secret Manager e ESO) | ausente | P07 |
| Donos de Argo CD, OpenTofu e KEDA | ausente | P07 |
| Modelo live (Vertex): modelo, quota e orçamento aprovado | não definido; até aqui só `mock` | você |
| TTL, carência e retenção dos ambientes remotos | só padrões de ensaio local, não aprovados para nuvem | você, na ADR do P07 |
| Proteção de repositório no servidor | indisponível no plano free (rulesets e branch protection → 403) | você: plano/visibilidade, ou manter só proteção local |

## 7. Custos

- **GCP:** nenhum recurso, nenhum custo.
- **Inferência:** nenhuma chamada paga. Só o modelo `mock` e um transporte local controlado.
- **GitHub:** repositório privado no plano free. Os `make check` completos rodam no GitHub Actions, com cerca de 6 a 8 minutos por execução; só o P06 teve 7 delas, mais os checks de convenção de cada push. O consumo mensal total não foi medido.
- **Orçamento de nuvem:** não há orçamento aprovado. A estimativa por hora (FIN-01) depende da região e do envelope que você definir no P07.

## 8. Release, recuperação, rollback e teardown

**Demonstrado localmente:**

- release por conteúdo de fonte (`local-<12 hex>`);
- candidato local com layout OCI, verificação de bytes e promoção dos mesmos artefatos;
- elegibilidade de rollback e revogação;
- `make backup ENV=<id>` e `make restore-check BACKUP=<dir>`;
- teardown guardado de previews e staging, com evidência retida;
- `make down` não destrutivo.

A `main` recusa teardown, com exit 4 e nada alterado.

**Pendente (P07–P08):**

- publicação em registry e GitOps (REL-01);
- rollback remoto A→B→A (REL-02);
- restauração remota (REC-01);
- teardown guardado do projeto GCP (LIFE-01).

## 9. Limitações em aberto

1. Só o modelo `mock`. Vertex live, GCP, KEDA, Argo CD e o caminho remoto não foram executados.
2. Os manifests de deployment foram validados offline, contra schemas fixados. Não há cluster, admission controller nem registry.
3. Os IDs de imagem são locais e não são digests de registry; o descritor local é recusado como pronto para publicação.
4. Os valores de TTL, carência e retenção do ciclo de vida são padrões de ensaio local (ADR-0013 A3), não durações aprovadas para a nuvem.
5. A `main` genuína foi criada pela promoção. A preservação de dados numa promoção sobre uma `main` já existente só tem evidência de fixture (CD-05).
6. O enforcement server-side das convenções está `deferred`: a `main` não é protegida no plano atual, e quem integra confere os checks.
7. O `govulncheck` não alcança `vuln.go.dev` pelo proxy do sandbox, então o `make check` completo roda no runner hospedado.
8. O gRPC interno do Temporal roda sem TLS no Compose local, e a suíte de integração não roda com `-race`.
9. A resolução positiva do live permit só foi exercitada em fixtures (P05).
10. O container do agente é efêmero. Os ambientes rodando nele (a `main` local, o preview A e `local-p05-verify`) somem quando ele é recolhido, e ele reinicia quando fica ocioso. Código e evidência estão no Git.

## 10. Estado deste container

- **Em execução:**
  - a `main` local genuína (`rdv2-main`, `local-d04ea03cc35c`);
  - o preview A (`pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4`) e `local-p05-verify`, os dois em `local-5eddcefb7d89`;
  - o seletor `rdv2-access`, apontando para a `main`.
- **Limpeza do P06:** feita com a sua aprovação ([evidência](RDV2-WS-P06/cleanup/SUMMARY.md)). Ficaram:
  - `artifacts/private/` (CA, segredos dos ambientes em execução, ledger, evidência retida, backups);
  - as imagens das releases em uso e de `local-5a41933b6888` e `local-b359bc9a820e`;
  - o cache de build.

  Não há candidato de limpeza pendente.

## 11. Como demonstrar e como continuar

Demonstração local (README, "Onboarding sequence"; detalhes em `docs/engineering/local-foundation.md`):

```sh
make doctor
make bootstrap ENV=local-dev && make trust
make build && make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
make smoke ENV=local-dev
make test-mcp ENV=local-dev          # cliente MCP real com OAuth no navegador
make test-workflows ENV=local-dev    # jornada durável
make test-maestro ENV=local-dev && make test-observability ENV=local-dev
make test-lifecycle                  # ciclo de vida efêmero numa fixture descartável
make check-deployment                # manifests de preview/staging/main
make test-local-acceptance MODE=fresh   # aceitação local consolidada (ver o guia do harness)
```

Depois abra `https://localhost:8443`, onde o login é real no Keycloak.

Para adicionar uma capacidade, siga o README ("Extending") e o playbook `docs/engineering/playbooks/capability-api-mcp.md`: contrato canônico antes do código, um caso de uso compartilhado entre os adapters HTTP e MCP, `make generate` e `make check`. O drill de extensão do P06 é um exemplo executado (`RDV2-WS-P06/extension-drill/`).

## 12. Próximas ações

1. Você fornece os insumos da seção 6 e pede o refinamento do RDV2-WS-P07.
2. Eu escrevo o prompt executável do P07 e as ADRs de capacidade e serviços gerenciados para a sua revisão, antes de qualquer recurso pago.
3. Depois do P07 verificado, o P08 exercita o ciclo remoto e fecha a v0.1.0, com a tag só no fim.
