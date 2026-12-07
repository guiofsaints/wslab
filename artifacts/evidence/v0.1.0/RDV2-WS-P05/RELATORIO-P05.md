# RELATÓRIO — RDV2-WS-P05 (Maestro limitado, OTel/LGTM, auditoria/uso e comportamento sob falha)

Prompt: [prompts/RDV2-WS-P05.md](../../../../prompts/RDV2-WS-P05.md), revisão 1.0. Data: 2026-12-07 (horário -03:00). Repositório privado `guiofsaints/rdv2-lab`.

## 1. Resultado

**Estado atual (reavaliação de 2026-12-07, 15:27 -03:00): P05 está integrado em `main` (`2428e3a`, PR #8) e a verificação local foi reaberta para os gates afetados pela revisão:** F01 → A10, F02 → A09, F03 → A23/A25, F04 → §6 e a evidência de A09/A10/A26 (detalhes no §12). Os demais gates mantêm a evidência e as limitações abaixo.

Registro histórico (11:25 -03:00, antes da integração e da revisão): o P05 foi declarado `verified` no escopo local e ainda não integrado. Os 26 gates P05-A01..A26 tinham evidência local atribuível ([índice de evidência](../../../../docs/execution/evidence-index.md#rdv2-ws-p05--bounded-maestro-otellgtm-auditusage-and-failure-behavior-local--github-actions-2026-12-07)).

- `ops/evidence/p05-evidence.sh` passou 19/19 passos com exit 0 em dois ambientes. O primeiro é o fresco `local-p05-fresh`. O segundo é o retido `local-dev`, com upgrade P04 → P05 que só adicionou linhas documentadas.
- `make check` completo passou com exit 0 no GitHub Actions nas duas fontes, com `No vulnerabilities found.`:
  - `8edfd91`, a fonte testada em runtime: run 47828510908.
  - `e391555`, a fonte final: run 47839870144.
- Modelo: somente o modo determinístico `mock`.
  - **Adaptador Vertex verificado localmente; Vertex ao vivo não executado.**
  - **GCP não implantado.**
  - Nenhuma inferência paga, nenhum release, tag ou imagem publicada.

## 2. Identidades

| Item | Valor |
| --- | --- |
| Base | `main` `2e0f8f4` (P04 integrado) |
| Branch | `feat/rdv2-ws-p05-bounded-maestro-observability` (push sem force) |
| Commits | `0496ba7` banco (migração `00005`); `eb81fa8` limites do Maestro, ToolInvoker e adaptador Vertex; `8d72ce8` testes de integração; `721468f` leitura de uso + web; `b7f86c2` custo por sucesso; `9993fd7` LGTM, correlação e dashboards; `333f797` suíte de crash/queda; `9576ea9` procedimento de evidência; `b572052` formatação; `8edfd91` docs/ADRs/CHANGELOG; `e391555` teste do 4º tool call (apenas testes) |
| Fonte testada em runtime | `8edfd91`, build limpo, release `local-8a7612c9cfcc` (imagens locais: api `e4011dd92967…`, web `f812e2370aba…`, entry `13f898d89e4f…`, worker/dispatcher `eb8150086d92…`; não são digests de registry) |
| Helpers do `make check` | `ci/rdv2-ws-p05-source-check`: `13881e2` → `8edfd91`; `4ea9942` → `e391555`. O commit do workflow não faz parte da fonte verificada |
| Pins novos | `grafana/otel-lgtm:0.42.0@sha256:4985d774…81f1` (Collector 0.166.0, Tempo 3.1.1, Loki 3.7.11, Prometheus 3.16, Grafana 13.3.2); `google.golang.org/genai` v1.80.0; OTel Go metric/log v1.48, bridge `otelslog` v0.21.1 |
| Contrato | HTTP `0.4.0` (OpenAPI 3.0.3), `ModelMode` com `vertex`; esquema `5` |

Arquivos alterados, por motivo:

- **Banco:** `00005` (ledger, permit live, binding do operador, `followup-budget@2`). Os arquivos `00003` e `00004` não mudaram (teste `TestAppliedMigrationsAreImmutable`).
- **Domínio e aplicação:** reservas, spans por etapa, cálculo de custo e custo por sucesso.
- **Adapters:** PostgreSQL (admissão live com savepoint, ledger) e Vertex.
- **Contrato e geração:** `openapi.yaml`, `httpgen`, `schema.gen.ts`, além da rota de uso e da seção web.
- **Plataforma:** `compose.yaml` (bundle LGTM, driver `fluentd`, segredo do Grafana), `platform/local/observability/` (configs e três dashboards), `telemetry.go` (logs, métricas de processo), outbox, projeção do dispatcher.
- **Testes e procedimentos:** `tests/integration/maestro_test.go`, `tests/mcp/maestro_live_test.go`, `tests/mcp/observability_live_test.go`, `make test-maestro`, `make test-observability`, `ops/evidence/p05-evidence.sh`, smoke (allowlist de portas loopback).
- **Docs:** ADRs 0005 A5, 0008 A3 e 0011 A3, mais os documentos listados no §8.

## 3. Decisões e trade-offs

- **Serialização live da execução inteira.** Um único permit para o estudo todo, mantido da admissão até o estado terminal, inclusive durante `awaiting_approval`. O concorrente falha na hora com `live_busy`, sem fila. Isso é simples e seguro, ao custo de throughput zero em paralelo, o que é aceitável para um estudo com um operador.
- **Trabalho de provedor desconhecido.** Uma tentativa interrompida depois da reserva fica `unknown`/`superseded` e continua gasta. O permit vira `uncertain` e bloqueia novas admissões live até uma resolução atribuível. A porta `ResolveLivePermit` existe; o comando do operador ficou para o P07. Uma resposta que chega atrasada vira observação `late` e nunca publica proposta.
- **Reservas finitas de contexto.** Limite de entrada conservador calculado sobre os bytes montados (18.432 por tentativa, 55.296 por execução) e limite de saída de 512 (1.536 por execução), reservados antes de chamar o adapter. Isso superestima o consumo de propósito, porque o tokenizer do provedor não é consultado.
- **Auditoria versus telemetria.** Auditoria e uso são estado durável no PostgreSQL, gravados na mesma transação. Telemetria é best-effort, com fila limitada que não bloqueia. Uma queda do collector com restart de API e worker não alterou auditoria, uso nem efeito.

## 4. Testes, falhas iniciais e correções

- **Suítes:** unitários Go; integração com 11 testes P05 mais os do P04; MCP real; e2e (inclui a seção de uso); workflows do P04; `make test-maestro`; `make test-observability`; smoke; headers do entry.
- **Recuperação real de processo:**
  - Worker morto com SIGKILL depois da reserva: o orçamento passa de `1|1|2|512` para `2|1|3|1024` com o mesmo prazo, e a tentativa 1 fica `unknown|superseded`.
  - PostgreSQL parado depois da reserva, com o worker reiniciado durante a queda: mesmo resultado, e nenhum desconhecido virou zero.
- **Investigação reproduzível:** o passo `15-investigation` localiza, para uma execução conhecida, trace, logs Go e do entry, execução concluída, tentativas de uso e chamadas de modelo. Na interface, o caminho é Grafana `http://127.0.0.1:3300` → pasta RDV2 → *Reference journey* → variável `execution_id`.
- **Falhas iniciais e correções (detalhe no índice de evidência):**
  - O smoke rejeitava as novas portas loopback; foi criada uma allowlist.
  - Logs web sumiam porque eram emitidos antes de o collector ficar pronto; resolvido com `depends_on: service_healthy`.
  - O filtro de rota do Loki estava errado, porque o label é structured metadata.
  - O marcador aparecia no path da URL; o teste foi redesenhado.
  - A evidência estava sendo gravada no diretório de dados do LGTM; foi movida.
  - O caso de migração não documentada no self-test foi corrigido.
- **Lacuna encontrada na revisão final:** o gate A03 pede a recusa do 4º tool call, mas só o 4º model call tinha teste dedicado. O `e391555` adiciona `TestToolLimitAndExcessReservation`. `make test-maestro` passou com exit 0. A primeira tentativa rodou os testes live contra o `local-dev`, que ainda ocupava a porta 8443; ela foi mantida como attempt1.

## 5. Evidência de modelo, separada

| Tipo | Situação |
| --- | --- |
| Jornada determinística (`mock`) | Executada em todos os ambientes |
| SDK GenAI com transporte local | Verificado: wire, configuração explícita, uma requisição por tentativa nos casos 200, 429, 5xx, malformado, timeout e cancelamento; entrada acima do limite é recusada antes do envio |
| Vertex AI ao vivo | **Não executado** |
| GCP | **Não implantado** |

## 6. Uso e custo

- No modo `mock`, as quantidades são `synthetic` e o custo é `not_applicable`; nunca recebe preço.
- O ledger distingue `provider_reported`, `reserved_only`, `not_reported` e `not_applicable`. Uso ausente do provedor é `unknown`, não zero.
- Custo por sucesso:
  - `undefined` quando não há sucessos.
  - `partial` quando a lista é truncada ou falta preço.
  - Inclui tentativas e execuções que falharam.
- **Não há tabela de preços real provisionada.** A aritmética de rate card foi testada só com fixture. Uma execução live hoje teria custo `unknown`.
- Custo medido em nuvem: nenhum, porque não houve consumo.

## 7. Reprodução, acesso e inventário

```
make build                                  # RDV2_BUILD_EXTRA_CA=$HOME/.ccr/ca-bundle.crt no container do agente
make up ENV=<id> && make seed ENV=<id> SEED_FOREIGN=1 && make trust
make test-maestro ENV=<id>
make test-observability ENV=<id>
RDV2_PEER_PROJECT=<outro projeto> ops/evidence/p05-evidence.sh <id> [--self-test]
```

- **Acesso:** Grafana `127.0.0.1:3300`, usuário `admin`, senha no segredo gerado do ambiente (nunca `admin`/`admin`); entry `127.0.0.1:8443`. Fluent Forward em `127.0.0.1:24224`. OTLP não é publicado.
- **Recursos de memória e disco medidos:** collector com cerca de 480 MiB de RSS. Dados: Tempo 15 MiB, Prometheus 2 MiB, Loki 1 MiB, Pyroscope 75 MiB.
- **Em execução agora:** `rdv2-local-p05-verify`, todos os serviços na porta 8443.
- **Parados e retidos:** `local-dev` (esquema 5) e `local-p05-fresh`. Os volumes foram preservados.

## 8. Documentação

Atualizados:

- ADRs 0005 A5, 0008 A3 e 0011 A3, e a tabela de amendments.
- `maestro-and-workflows.md`, `observability-and-finops.md`, `local-foundation.md`, `contracts.md`, `runbooks.md` e README.
- `acceptance.md`, `traceability.md`, `implementation-plan.md`, `status.md`, `evidence-index.md`.
- `versions.lock.yaml` e CHANGELOG.

Sem mudança, porque o P05 não altera o que eles descrevem:

- `identity-and-security.md`: identidade e escopos MCP iguais.
- `release-and-recovery.md`: sem release nem restore.
- `gcp-study-profile.md`: nada remoto.

Ficam pendentes no remoto/live (P06-P08): Vertex ao vivo, telemetria e FinOps em nuvem, e o comando do operador para resolver permit incerto (P07).

## 9. Achados e candidatos à limpeza (nada foi removido)

| Achado | Situação |
| --- | --- |
| O Grafana do bundle subia com `admin`/`admin`, porque `GF_*__FILE` não é suportado pela imagem | Corrigido com `$__file{}`; verificado (segredo 200, `admin` 401) |
| O Loki indexava `service.instance.id` | Corrigido com os labels de índice padrão do distributor |
| O resolver do entry guarda o IP da API por 10 s, então logo após recriar a API pode vir um 504 | Documentado; o cliente repete com o mesmo requestId (idempotente) |
| O Pyroscope do bundle não é usado (75 MiB) | Aceito; desligar exige mudar o script da imagem |
| O comando do operador para permit `uncertain` não existe | Adiado para o P07 (só a porta existe) |

Candidatos à limpeza, aguardando sua decisão:

- `/tmp/p05/lgtm`: 2,6 GB, scratch de exploração da imagem.
- `/tmp/p05/gtest`: 66 MB, teste do Grafana.
- `/tmp/p05-base`: 633 MB, worktree da reconstrução do baseline P04.
- `/tmp/p05-helper`: 8 MB, worktree do helper.
- Branch `ci/rdv2-ws-p05-source-check`.
- Volumes `rdv2-local-p05-fresh_*` e `rdv2-local-p05-verify_*` (cerca de 330 MB recuperáveis no Docker).
- Imagens intermediárias `rdv2-*` (cerca de 2,9 GB recuperáveis) e o build cache (cerca de 1,5 GB).

Mantidos como evidência: `local-dev` e `artifacts/evidence/v0.1.0/RDV2-WS-P05/`. Os itens de limpeza pendentes do P04 continuam no relatório de correções do P04, §10.

## 10. PR e próxima ação

- Estado atual: o [PR #8](https://github.com/guiofsaints/rdv2-lab/pull/8) foi integrado às 11:32:31 (-03:00). O registro de integração está no [PR #9](https://github.com/guiofsaints/rdv2-lab/pull/9), que continua aberto e só tem documentação e evidência.
- Próxima ação: executar RDV2-WS-P05-CORRECTIONS (F01–F04, gates P05-C01..C10). O status `verified` só volta quando esses gates passarem.
- O P06 não foi iniciado. A limpeza continua sendo uma decisão separada.
- Histórico: na entrega, o PR #8 estava aberto para revisão e a integração dependia da sua aprovação explícita.

## 11. Integração (2026-12-07)

- **Autorização:** você escolheu "Integrar agora" às 11:32:14 (-03:00).
- **Pré-checagem antes do push:**
  - A cabeça revisada do PR #8 era `2428e3afd48b4542a5b192de69ae82d5b5bf4ed7`.
  - A `main` estava em `2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da`, ancestral da cabeça e sem merge commits.
  - O PR estava `clean` e os checks da cabeça estavam verdes.
- **Push:** fast-forward `2e0f8f4..2428e3a`, sem force.
- **Verificação depois do push:**
  - `main` remota em `2428e3a`.
  - PR #8 marcado como merged às 14:32:31Z.
  - Check do push em `main` verde ([run 47843131834](https://github.com/guiofsaints/rdv2-lab/actions/runs/47843131834)).
- **Fontes, mantidas separadas:**
  - Runtime testado em `8edfd91`, com `make check` completo (run 47828510908).
  - `e391555` só adiciona o teste do P05-A03, com `make check` completo (run 47839870144).
  - `e391555..2428e3a` é só documentação e evidência e não teve um `make check` completo próprio.
  - A cabeça integrada é `2428e3a`.
- **Ressalva:** os hooks do repositório não estavam instalados neste clone do agente, então nenhum hook rodou nos pushes. Nada foi contornado. Depois do seu pedido, rodei a checagem do pre-push nos intervalos exatos que foram enviados, e ela passou. O `make hooks` agora está instalado.
- **Registro:** `integration/01-preflight-and-integration.log`.

## 12. Reavaliação após a revisão (2026-12-07, 15:27 -03:00)

Depois da integração, a sua revisão mostrou que parte da evidência acima não prova o que afirmava. A integração continua valendo. A verificação local foi reaberta só para os gates afetados:

| Achado | O que falta provar | Gate afetado |
| --- | --- | --- |
| F01 | Um dono antigo pausado depois da última autorização local e antes do envio real. O `fakeLive` conta a chamada antes de bloquear, então nenhuma barreira no nível do transporte foi exercitada. Além disso, o prazo expirado da tentativa basta hoje para o `ResolveLivePermit` liberar o permit. | A10 |
| F02 | Os concorrentes rodam no mesmo processo de teste, com pools separados. A espera de um `dueAt` futuro depois de uma aprovação válida não foi exercitada. | A09 |
| F03 | `TestObservabilityRedactionAndCardinality` ignora o erro de leitura do arquivo de traces e vários erros de decodificação JSON. Evidência ausente ou inválida pode passar como "nenhum vazamento". | A23, A25 |
| F04 | Não há procedimento de recuperação do permit utilizável e exercitado. O método atual não confere o estado da engine, a retirada do caminho de envio nem a conclusão no provedor. | §6, A09, A10, A26 |

Identidades preservadas:
- O runtime foi testado em `8edfd91` (release `local-8a7612c9cfcc`).
- `e391555` só adiciona o teste do A03 e a seleção dele no `test-maestro`.
- `e391555..2428e3a` é só documentação e evidência. Não houve `make check` completo em `2428e3a`; o run 47843131834 é só o check de convenções do push em `main`.
- Os helpers `13881e2` e `4ea9942` não fazem parte da fonte do produto.
- Os hooks do repositório não estavam instalados no clone do agente durante os pushes do P05. A checagem do pre-push passou depois, nos intervalos enviados, e os hooks estão instalados para o trabalho novo.
- O `local-dev` retido usa um baseline do P04 reconstruído.

As correções seguem em RDV2-WS-P05-CORRECTIONS, com relatório próprio em `corrections/RELATORIO-P05-CORRECTIONS.md`.
