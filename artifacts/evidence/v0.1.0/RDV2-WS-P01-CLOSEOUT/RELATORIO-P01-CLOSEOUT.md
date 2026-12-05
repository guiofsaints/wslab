# Relatório RDV2-WS-P01-CLOSEOUT — Revisão corretiva e fechamento verificado do P01

> **Atualização (2026-12-05, 20:55):** o P01 agora está **`verified`**. O `make check` completo passou em `4ade523` (GitHub Actions 47582551395, exit 0). A pergunta sobre os ADRs 0013-0016 foi encerrada como correção de proveniência. O texto abaixo é o registro do fechamento às 19:50 e foi mantido; as correções estão no [adendo](#10-adendo-após-a-revisão-de-4ade523).

| Campo | Valor |
| --- | --- |
| Prompt | `RDV2-WS-P01-CLOSEOUT`, revisão 1.0 (sobre `RDV2-WS-P01` rev 1.0) |
| Execução | 2026-12-05, 19:22 a 19:50 (America/Sao_Paulo) |
| Repositório | <https://github.com/guiofsaints/rdv2-lab> (privado, `github:1485075807`) |
| Branch / commits | `p01/local-foundation`: `1f96e31` (correções F01-F04), `ef1da3d` (asserção extra no harness), mais o commit de evidências e deste relatório. Push sem force. |
| Build verificado | release `local-6979222d0af3`, fonte `clean` em `ef1da3dd7e3da1ecdf231fed173662974f33cc31`, digest de conteúdo `sha256:6979222d0af388b10ca378e3d728df101fff736830c7d88ba7caee3391afad77` |
| Imagens locais | api `sha256:a8a6a8eb0dab…`, web `sha256:a4af3677f868…`, entry `sha256:f2f1ba70c0f2…` (IDs locais, nada publicado; completos em `local-dev/build.env`) |
| Ambientes | `local-dev` (retido), `local-closeout` (novo, criado por esta tarefa para provar armazenamento novo) |
| Modelo / nuvem | não executado / não executado |
| **Status P01** | **não `verified`**. F01-F04 corrigidos e reverificados; todos os passos passam, exceto `govulncheck` dentro de `make check`, que continua bloqueado pela rede da sandbox (A02/A12). |

## 1. Resultado em uma frase

Os quatro defeitos foram corrigidos com prova antes/depois. A reexecução completa passou no `local-dev` retido e no `local-closeout` novo, e o autoteste do harness detectou as cinco falhas injetadas. O único gate aberto é o `govulncheck` (vuln.go.dev negado pelo proxy). Por isso o P01 fica `in_progress`/bloqueado, não `verified`.

## 2. Achados corrigidos e decisões

| Achado | Causa | Correção | Prova |
| --- | --- | --- | --- |
| **F01** Cabeçalhos de confiança no entry | No Nginx, um `location` que define qualquer `proxy_set_header` não herda nenhum do bloco `server`. O `location /` (web) definia só `Upgrade`/`Connection`, então `Forwarded`, `X-Forwarded-*` e `X-Real-IP` forjados passavam e o `Host` virava `web:3000`. | Mudança mínima: repetir a política completa no `location /` (`platform/entry/nginx.conf`), com comentário para manter os dois conjuntos iguais. | Novo `make test-entry`: a imagem real do entry na frente de um upstream de eco (`tests/entry/echoupstream`), em projeto Compose separado `rdv2-entrytest`, sem porta publicada e sem endpoint de debug permanente. Antes (imagem `local-2b8b75c75533`): **exit 2**, 28 asserções falhando nas 4 rotas web (`f01-regression/entry-headers-before-fix-local-2b8b75c75533.log`). Depois: **exit 0** nas 10 rotas web e API; `traceparent` preservado; `Forwarded` removido (`*/10-entry-headers.log`). Página e assets carregam com TLS confiável (`*/11-e2e-ready.log`, 2 testes passaram). |
| **F02** Principal de runtime | O registro aceitava qualquer nome de principal, mas as migrações concedem privilégios aos papéis fixos `rdv2_app_runtime`/`rdv2_migrator`. | Opção escolhida: **restringir**. `rdv2.environment/v1` só aceita esses dois nomes e rejeita outros na validação do registro, antes de qualquer mutação. Teste `TestGrantsTargetSupportedPrincipals` mantém os GRANTs das migrações nesses papéis. | Fixture inválido rejeitado nos testes; cenário `17-unsupported-principal`: `make up` falha com o motivo e não cria contêiner, volume nem estado privado. Perfil normal passou em armazenamento novo (`local-closeout`) e retido (`local-dev`), sem apagar volume. |
| **F03** Helpers de evidência | `get`, `port_guard` e `restart` podiam retornar sucesso após falha (corpo antigo, falha de outra natureza, operação obrigatória falhando). | `http_probe`/`expect` limpam o corpo e retornam o código do curl em falha de transporte/TLS (`HTTP_STATUS=000`, corpo vazio); 503 esperado continua distinto de falha de transporte. `port_guard` exige a recusa específica da porta 8443 e confere prontidão e identidade do ambiente original. `restart` compara snapshot de propriedade/migrações e `/version`, retorna não zero em qualquer falha e sempre tenta restaurar. Sem `set -e` global. | `--self-test` (`local-dev/harness-self-test/00-self-test.log`): falha TLS sem corpo antigo, 200 onde 503 era esperado, outro ambiente falhando por motivo não relacionado (`local-missing`), `make down` falhando no restart e snapshot alterado: **todos retornaram 1** e o ambiente ficou pronto depois de cada caso. Controle: 503 com Postgres parado foi aceito quando esperado. |
| **F04** Documentos ativos desatualizados | `status.md` dizia "não enviado" e "repositório rdv2"; `AGENTS.md` mandava criar repositório novo e paralelizar nuvem; ADR de numeração sugeria renumerar; docs antigas falavam em quatro bancos; limpeza do mkcert com `-uninstall` sem escopo. | Notas datadas, histórico preservado (ver seção 6). | Diff do commit `1f96e31`. |

Outras decisões e registros:

- **Portabilidade do F02:** um servidor de banco compartilhado entre ambientes precisará de principais por ambiente, o que exige migração nova e um ADR. Isso ficou registrado no ADR-0013 e não foi desenhado agora.
- **ADRs 0013-0016 citados nas instruções do projeto:** a origem deles continua uma **pergunta em aberto para você**. O ADR-0013 deste repositório foi mantido; nada foi renumerado nem criado como placeholder.
- **Log `P01-govulncheck-eeacb1d.log`:** **ausente**. Ele não chegou a este ambiente (nem no repositório, nem nos arquivos do projeto). Registrei a ausência em `supplementary-review/README.md` sem reconstruir nada. Além disso, ele cobre uma head antiga e não substitui o gate na head final.

## 3. Incidente durante a tarefa (relato honesto)

A primeira execução de `make test-entry` usou o `--env-file` do ambiente, que define `COMPOSE_PROJECT_NAME=rdv2-local-dev` e sobrepôs o `name: rdv2-entrytest` do arquivo. O teste rodou dentro do projeto `rdv2-local-dev`: substituiu o entry e, no `down --remove-orphans`, removeu os contêineres do local-dev (api, web, postgres, collector, entry).

- **Volumes não foram afetados:** `rdv2-local-dev_pgdata` e `rdv2-local-verify_pgdata` ficaram intactos.
- **Restauração:** removi só os dois contêineres de teste (`rdv2-local-dev-upstream-1`, `rdv2-local-dev-entry-1`) e o `make up ENV=local-dev` restaurou o ambiente com o mesmo snapshot de propriedade/migração.
- **Correção:** `-p rdv2-entrytest` obrigatório e sem `--remove-orphans`. As execuções seguintes mantiveram o local-dev rodando.

Uma execução preliminar completa em `1f96e31` mostrou que o cenário F02 não exibia nem conferia o motivo da rejeição. Corrigi em `ef1da3d` e refiz tudo nessa head. A execução preliminar não está na evidência retida; ela ficou só na sandbox, em `/tmp/prelim-local-dev-1f96e31`.

## 4. Comandos e resultados reais

Procedimento: `RDV2_EVIDENCE_ROOT=artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT ops/evidence/p01-evidence.sh <env>`. O `commands.tsv` registra o exit code do próprio comando, não de `tee`/`echo`.

| Passo | `local-dev` (retido) | `local-closeout` (novo) |
| --- | --- | --- |
| 01 `make help` / 02 `make doctor` | 0 / 0 | 0 / 0 |
| 03 `make check` | **2** (só `govulncheck`: `Forbidden (agent proxy: no rule or network setting allows this host)`) | **2** (idem) |
| 04 `make build` | 0 | 0 (mesma release) |
| 05 `make up` | 0 | 0 (volume `rdv2-local-closeout_pgdata` criado, migração 1 aplicada, propriedade inicializada) |
| 06 `status` / 07 `migrate` (rerun) / 08 `smoke` | 0 / 0 / 0 | 0 / 0 / 0 |
| 09 `make test-integration` | 0 | 0 |
| 10 `make test-entry` (F01) | 0 | 0 |
| 11 `make test-e2e` (Chrome, TLS verificado) | 0 | 0 |
| 12 propagação OTel | 0 | 0 |
| 13 banco indisponível (503 `database_unavailable`) | 0 | 0 |
| 14 collector fora | 0 | 0 |
| 15 guarda de porta (recusa específica de `local-verify`) | 0 | 0 |
| 16 restart com persistência | 0 | 0 |
| 17 principal não suportado (F02) | 0 | 0 |
| 18 logs / 19 guarda de segredos | 0 / 0 | 0 / 0 |
| `--self-test` (F03) | 0 (5 de 5 falhas detectadas) | — |
| Retorno ao `local-dev` após o `local-closeout` | `down local-closeout`, `up`, `status`, `smoke`: todos 0; snapshot de propriedade/migração idêntico ao anterior (`local-dev/20-return-after-fresh-run.log`) | — |

O exit final do procedimento é 1 nos dois ambientes por causa do `03-check`. Isso é o comportamento esperado do harness, sem mascarar nada.

## 5. Matriz A01-A13 atualizada

| Gate | Status | Evidência (em `RDV2-WS-P01-CLOSEOUT/`) |
| --- | --- | --- |
| A01 identidade de fonte/ferramentas | verified | `*/00-source-and-tools.txt` |
| A02 `make check` + build | **blocked** (govulncheck) | `*/03-check.log`, `*/04-build.log`, `build.env` |
| A03 contrato e geração | verified | `*/03-check.log` |
| A04 armazenamento novo, migração, integração | verified | `local-closeout/05-up.log`, `07`, `09` |
| A05 banco indisponível | verified | `*/13-db-unavailable.log`, `ui-degraded.png` |
| A06 entry/TLS/navegador (inclui F01) | verified | `*/10-entry-headers.log`, `f01-regression/`, `*/11-e2e-ready.log` |
| A07 smoke | verified | `*/08-smoke.log` |
| A08 identidade e persistência | verified | `*/16-restart-persistence.log`, `local-dev/20-return-after-fresh-run.log` |
| A09 registro de ambiente (inclui F02) | verified | `*/03-check.log`, `*/17-unsupported-principal.log` |
| A10 proposta de deploy | verified | `*/03-check.log` |
| A11 telemetria | verified | `*/12`, `*/14`, `*/16` |
| A12 procedimento completo (inclui F03) | **blocked** (depende de A02) | `*/commands.tsv`, `local-dev/harness-self-test/` |
| A13 documentação e handoff (inclui F04) | implemented, aguardando sua revisão | este relatório, `docs/execution/*` |

## 6. Documentos e ADRs alterados

- `AGENTS.md`: nota datada do estado atual (repositório existente `rdv2-lab`, local-first, sem nuvem antes do gate P06/P07). As frases sobre "novo repositório `rdv2`" e "paralelizar nuvem" foram ajustadas.
- `docs/execution/status.md`: o branch foi enviado; a intenção original "rdv2" ficou marcada como superada; nova linha no log; bloqueios e handoff atualizados.
- `docs/execution/evidence-index.md`: nova tabela do closeout; a tabela da primeira execução ficou como histórico.
- `docs/architecture/adr/0013-…md`: nota de principais suportados com a implicação de portabilidade, e nota de numeração como pergunta de proveniência. `docs/architecture/adr/README.md`: mesma redação de numeração.
- `docs/platform/gcp-study-profile.md` e `docs/platform/release-and-recovery.md`: nota de escopo dizendo que a lista de quatro bancos foi superada pelo inventário por ambiente do ADR-0010.
- `docs/engineering/local-foundation.md`: remoção do CA escopada com `CAROOT=artifacts/private/ca` depois de conferir sujeito e fingerprint (nunca `mkcert -uninstall` sem escopo); `make test-entry`; `--self-test`; erro de principal no troubleshooting. Também `README.md` e `docs/engineering/agent-harness.md` (`make test-entry`).
- `RDV2-WS-P01/RELATORIO-P01.md`: só uma nota no topo dizendo que o scanner não era o único problema, com link para este relatório; o conteúdo histórico ficou igual.

## 7. Avisos e bloqueios

1. **Bloqueio A02/A12:** `make check` na head final, numa rede que alcance `https://vuln.go.dev`. Comando: `make check`. Todo o resto do `make check` passou.
2. **Pergunta em aberto:** de onde vêm os ADRs 0013-0016 e o `api-governance.md` citados nas instruções do projeto.
3. **Não exercitado:** trust no seu navegador Windows (fora do gate P01). Na sandbox, o navegador usado foi o Chrome com verificação TLS ativa.
4. O registro de propriedade do `local-dev` mantém `initialized_by_release=local-2f43ce6612eb` como dado histórico. Isso é esperado, porque a linha é imutável.

## 8. Inventário de limpeza (nada foi removido)

A lista exata, com IDs completos, caminhos e tamanhos, está em `cleanup-inventory.txt`. Resumo:

- **Contêineres:** projeto `rdv2-local-dev` rodando (manter).
- **Volumes:**
  - `rdv2-local-dev_pgdata` e `rdv2-local-verify_pgdata` (manter);
  - `rdv2-local-closeout_pgdata` (criado por esta tarefa; candidato à remoção com sua aprovação).
- **Rede:** `rdv2-local-dev_default`.
- **Imagens `rdv2-{api,web,entry}`:** 10 releases locais. A atual é `local-6979222d0af3`; as outras nove são candidatas.
- **Imagens base fixadas e cache:** imagens base, golang, golangci-lint e sqlc, mais cerca de 6,9 GB de build cache. São cache compartilhado.
- **Diretórios:**
  - `artifacts/private/environments/local-closeout` e `local-verify`;
  - `node_modules`, `apps/web/.next` e `tests/e2e/test-results`;
  - arquivos de rascunho em `/tmp` (listados no inventário).
- **Trust stores da sandbox:**
  - `/usr/local/share/ca-certificates/mkcert_development_CA_222187067665653781541078823832951295393.crt` e o NSS em `$HOME/.pki/nssdb`;
  - remover só depois de conferir sujeito e fingerprint `3D:5F:48:16:…:09:63`, com `CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall`.
  - A chave privada do CA fica em `artifacts/private/ca` até a limpeza aprovada. Ela não está no Git nem na evidência.

## 9. Recomendação sobre `main`

Depois que o `make check` passar na head final, crie `main` a partir dessa head verificada e torne-a o branch padrão antes do P02. Isso **não** foi feito aqui: este prompt não autoriza mudar o branch padrão e pede para não criar `main` na head revisada atual.

**P02 não foi iniciado.**

## 10. Adendo após a revisão de `4ade523`

**Gate A02/A12.** O `make check` completo rodou no GitHub Actions, execução [47582551395](https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395), sobre `4ade52374031c1f3c30112370f8c38935ef9ffc7`, das 20:28:18 às 20:31:47.

- Resultado: `0 issues.`, `No vulnerabilities found.`, `check: OK`, `make_check_exit=0`. O exit vem de `${PIPESTATUS[0]}` do `make`, não do `tee`.
- O log do job está guardado sem alteração em `supplementary-review/github-actions-47582551395/`, com SHA-256 e procedência. O ZIP do artefato não pôde ser baixado daqui, porque o proxy nega o host de blob, mas o log do job traz a mesma saída.
- As falhas históricas do `make check` na sandbox (`*/03-check.log`) foram mantidas.
- A stack não foi reexecutada: o delta depois de `ef1da3d` é só de evidências e documentos.

**Proveniência dos ADRs 0013-0016.** A pergunta foi encerrada; não é uma pendência sua.

- A revisão mostrou que nem as fontes no repositório nem o prompt P01 sustentam essa exigência; a alegação entrou no repositório em `6458c5b`.
- Precisão sobre a origem: as "instruções do projeto" citadas são as instruções configuradas neste projeto do Claude, fora do repositório. Elas mencionam ADRs 0013-0016, `api-governance.md` e OpenAPI 3.1.2, sem documento correspondente.
- Os documentos agora dizem isso (ADR-0013, registro de ADRs, ADR-0005). Nada foi renumerado e nenhum placeholder foi criado.

**Ajustes de rotulagem deste relatório:**

- **Seção 8:** leia como "nenhuma limpeza final foi executada". O incidente da seção 3 removeu contêineres do `local-dev`, sem afetar volumes.
- **Build cache:** de cerca de 6,9 GB de build cache, só uns 38 MB eram recuperáveis na captura. Não há promessa de liberar 6,9 GB.
- **IDs de imagem:** os do cabeçalho são do build da rodada `local-dev` (22:41:31Z). O build da rodada `local-closeout` (22:44:43Z) tem a mesma release `local-6979222d0af3`, com IDs locais diferentes: api `8e8da6e2d064`, web `bbd11063982f`, entry `e016227f6e00`. O retorno ao `local-dev` usou este segundo build e passou no smoke.
- **Seção 2, F03:** o primeiro caso negativo usa um arquivo de CA inválido (`curl 77`). Ele prova a propagação do erro de transporte e a ausência de corpo antigo; não é uma rejeição de certificado remoto (`curl 60`). Esse controle negativo de certificado está no E2E.

**Documentos alterados no encerramento:**

- `ROADMAP.md`: estado atual e próximo passo;
- `docs/platform/gcp-study-profile.md`: repositório existente e sequência P06/P07;
- ADR-0013, `docs/architecture/adr/README.md` e ADR-0005: correção de proveniência;
- `docs/execution/status.md` e `docs/execution/evidence-index.md`.

O patch `P01-docs-provenance-4ade523.patch` citado na revisão não veio anexado. As mudanças foram escritas a partir da descrição da revisão.

**Matriz A01-A13:** todos `verified`. A02 e A12 fecham com a execução acima; A13 fecha com este encerramento documental.

**Continuam pendentes com você:** criar `main` a partir da head final do P01 e torná-la padrão, decidir a limpeza e pedir o refinamento do P02. O P02 não foi iniciado.
