# Revisão do fechamento do P01 — head 4ade523

| Campo | Resultado |
| --- | --- |
| Data | 2026-12-05, America/Sao_Paulo |
| Repositório | <https://github.com/guiofsaints/rdv2-lab> |
| Fonte efetivamente testada | `4ade52374031c1f3c30112370f8c38935ef9ffc7` |
| `make check` completo | **PASSOU — `check: OK`, `make_check_exit=0`** |
| Execução GitHub Actions | <https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395> |
| Horário do comando | 20:28:18–20:31:47, America/Sao_Paulo |
| Go / Node / pnpm | `1.26.11` / `24.23.0` / `10.34.9` |
| Parecer sobre F01–F03 | Correções confirmadas no código e nas evidências específicas |
| Parecer sobre F04/A13 | Restam ajustes documentais; patch preparado e validado, ainda não aplicado à branch do P01 |

## 1. O bloqueio do check foi resolvido

O job executou o `make check` existente, sem retirar etapas, após instalação das dependências fixadas, `go mod verify` e `pnpm install --frozen-lockfile`. O checkout foi explicitamente fixado e conferido em `4ade52374031c1f3c30112370f8c38935ef9ffc7`.

As etapas passaram: formatação Go, `go vet`, golangci-lint (`0 issues`), testes Go de unidade/contrato/arquitetura, govulncheck, validação de registros/propostas, Prettier, ESLint, TypeScript, fronteira web e comparação de cinco saídas geradas em duas gerações isoladas.

Trechos relevantes do log:

```text
No vulnerabilities found.
check-generated: 5 declared outputs match two isolated regenerations
check: OK
make_check_exit=0
```

O arquivo `P01-make-check-4ade523.log` foi extraído sem alteração do artefato do GitHub. SHA-256 do log: `17f3008ae53bedecc24aa611c255998435bb17eb07d6968f8d85c5bda6af45e4`. O ZIP original do artefato foi conferido contra o digest publicado pelo GitHub: `d013d964730cf286d1ba4c07cf516f757695ae063b705829a6026fcac7434283`.

Antes disso, a revisão executou o scanner isolado com sucesso e tentou o `make check` neste ambiente. A tentativa local retornou 2 porque Docker não está instalado; somente golangci-lint e geração, que usam Docker, falharam. Esses registros foram preservados separadamente. O resultado que fecha o check é a execução completa do GitHub, não a composição artificial de dois comandos parciais.

### Alteração remota realizada para executar o pedido

Foi criada a branch auxiliar `verification/p01-check-4ade523`, a partir de `4ade523`, e acrescentado somente `.github/workflows/p01-check-once.yml`, no commit `06bf3ce7d9ebc93aa88023e9facf1c5b2592710f`. O workflow usa actions oficiais fixadas por SHA e token com `contents: read`. Seu trigger é limitado ao arquivo de workflow nessa branch.

O SHA do workflow é diferente do SHA testado: o próprio job faz checkout de `4ade523` e confere `git rev-parse HEAD`. Isso é uma verificação avulsa para atender ao pedido de executar o check, não a implantação do pipeline de release do P07.

A branch `p01/local-foundation` foi reconferida e permanece em `4ade523`. Nenhuma `main` foi criada; não houve merge, publicação de imagens, deploy da aplicação, provisionamento GCP nem limpeza da sandbox do agente.

## 2. Revisão das correções

| Achado | Parecer | Evidência e limite |
| --- | --- | --- |
| F01 — headers do Nginx | Resolvido | `location /` repete o conjunto completo de headers de confiança. O teste observa o upstream de eco em dez rotas, com TLS verificado, rejeição dos valores forjados e propagação de `traceparent`. Há falha anterior e sucesso posterior registrados. |
| F02 — principal do banco | Resolvido por restrição explícita | O validador aceita somente `rdv2_app_runtime` e `rdv2_migrator`. A validação ocorre antes da criação de recursos. A fixture e o cenário de principal alternativo verificam o motivo da rejeição e a ausência de recursos. A limitação de portabilidade está documentada. |
| F03 — falsos positivos no harness | Resolvido | `http_probe` esvazia o corpo e propaga erro; `expect` exige o HTTP esperado; a guarda de porta exige o diagnóstico específico e identidade; o restart compara snapshots e registra falhas obrigatórias. Os cinco casos negativos e a recuperação estão nos logs. |
| F04 — documentação ativa | Parcialmente resolvido na branch atual | `AGENTS.md` e parte do status foram corrigidos. O ROADMAP, uma instrução do perfil GCP e as atribuições de fontes ainda precisam do patch documental anexo. |

O primeiro caso negativo do autoteste do harness usa um arquivo de CA inválido, produzindo `curl 77`. Ele demonstra propagação do erro e ausência de corpo antigo; não deve ser descrito especificamente como uma rejeição de certificado remoto `curl 60`. Isso é uma precisão do relato, não um novo bloqueio: o E2E preservado também tem controle negativo de verificação do certificado.

### Incidente do Compose

A causa relatada foi corrigida: `up`, `run` e `down` do teste usam explicitamente `-p rdv2-entrytest`; o `down` do teste não usa `--remove-orphans`. O Compose de teste não publica portas nem define volumes nomeados. As evidências posteriores usam o projeto isolado e mostram o retorno do `local-dev` com seus dados persistentes.

O título “nada foi removido” no inventário/relatório deve ser entendido e, no próximo handoff, redigido como **“nenhuma limpeza final foi executada”**. O incidente removeu contêineres e está documentado; os volumes foram preservados. Isso não exige nova execução por si só.

### IDs das imagens e commits

Os IDs do resumo do relatório correspondem à primeira rodada, `local-dev`, às 22:41:31 UTC. O inventário corresponde ao segundo build, `local-closeout`, às 22:44:43 UTC. Ambos usam a release `local-6979222d0af3`, com IDs locais diferentes. O retorno ao `local-dev` usa os IDs do segundo build e passou no smoke. Basta rotular as duas rodadas no resumo; não há contradição de runtime a resolver.

As evidências de runtime continuam vinculadas corretamente a `ef1da3d`. O delta `ef1da3d` → `4ade523` acrescenta evidências e altera dois documentos, sem alterar código da aplicação, configuração de runtime ou harness. Os dois documentos fazem parte do manifesto de fonte; portanto, não se afirma que o digest de toda a árvore final seja idêntico ao do build anterior.

## 3. De onde vieram os supostos ADRs 0013–0016

**Não foi encontrada uma fonte que sustente essa exigência no material disponível. Ela não é uma pendência do proprietário.**

O rastreamento encontrou:

1. Os 22 arquivos originalmente fornecidos e o registro do baseline `29afc61` contêm ADRs 0001–0012, sem a alegação de ADRs 0013–0016 para governança de APIs.
2. O prompt P01 original manda descobrir o próximo número disponível e aponta ADR-0005 e os documentos de contratos como fontes da governança. Não exige aqueles quatro ADRs.
3. A primeira ocorrência verificável da alegação aparece em texto novo do commit de implementação `6458c5b`: nota de numeração do ADR-0013 e registro de ADRs. A frase atribui a exigência a “project instructions” sem citar uma fonte.
4. O relatório em `eeacb1d` repete a alegação e acrescenta `docs/architecture/api-governance.md`. A repetição não é uma fonte independente.
5. O prompt de CLOSEOUT preservou o relato como uma dúvida de proveniência. Com este rastreamento, essa dúvida deixa de justificar cobrar uma resposta ou um documento do proprietário.

Isso não prova que nenhum documento externo possível exista. Demonstra que a atribuição não é sustentada pelo conjunto de fontes e histórico revisados. A decisão é preservar o ADR-0013 atual, registrar a correção de proveniência e encerrar essa pendência. Não renumerar nem criar placeholders. Se uma fonte externa autêntica aparecer, suas decisões poderão ser reconciliadas então.

A atribuição paralela de uma exigência OpenAPI 3.1.2 também não foi encontrada nas fontes fornecidas. O patch qualifica essa atribuição sem alterar a decisão vigente de OpenAPI 3.0.3.

## 4. Ajustes documentais preparados

`P01-docs-provenance-4ade523.patch` altera somente:

- `ROADMAP.md`: estado atual e próximo passo, removendo a instrução vencida de refinar P01 do zero;
- `docs/platform/gcp-study-profile.md`: uso do repositório existente e sequência P06/P07;
- `docs/architecture/adr/0013-environment-identity-and-lifecycle.md`: correção de proveniência, sem renumeração;
- `docs/architecture/adr/README.md`: mesma correção no registro;
- `docs/architecture/adr/0005-shared-api-mcp-contracts.md`: qualificação da atribuição sem fonte a OpenAPI 3.1.2;
- `docs/execution/status.md`: retirada da pergunta indevida ao proprietário.

O patch passou por revisão independente e por `git apply --check` sobre os arquivos exatos de `4ade523`. Ele **não foi aplicado nem enviado à branch do P01**. Não modifica aplicação, dependências, migrações, testes ou configuração de runtime.

## 5. Estado de aceitação e próximo passo

| Critérios | Situação após esta revisão |
| --- | --- |
| A01, A03–A11 | Evidências existentes continuam válidas no escopo revisado; F01–F03 resolvidos. O check completo acrescenta verificação de contratos, validações, arquitetura, tipos, lint e geração na fonte final. |
| A02 | O subgate pendente de `make check` está resolvido por execução completa com exit 0 em `4ade523`; preservar também os builds e instalações já registrados. |
| A12 | O check que bloqueava o critério está resolvido. As provas de armazenamento novo, recuperação e execução completa continuam atribuídas às rodadas históricas, sem afirmar que a stack foi reexecutada no GitHub. |
| A13 | Falta incorporar a correção documental e atualizar o status/índice com esta evidência. O patch está pronto e revisado. |
| P01 global | Pronto para o encerramento documental; não foi marcado `verified` na branch remota por esta revisão. |

Para o agente local:

1. Conferir se a branch ainda está em `4ade523` ou se há mudanças posteriores relevantes. Preservar mudanças do usuário.
2. Guardar o log completo do GitHub e este parecer em um diretório de evidência suplementar do CLOSEOUT. Preservar as falhas históricas, sem reescrevê-las como sucesso.
3. Executar `git apply --check <caminho-do-patch>` e aplicar o patch. Se a branch tiver avançado, revisar o diff antes de adaptar qualquer contexto.
4. Atualizar a matriz e o índice de evidências: A02/A12 com o job e a fonte testada, A13 após conferir a consistência dos documentos. Registrar a correção de proveniência e os pequenos ajustes de rotulagem do relatório.
5. Registrar P01 como `verified` quando esse encerramento documental estiver incorporado e todos os critérios estiverem representados com suas evidências. Não é necessário repetir a stack inteira apenas por essas alterações documentais. Qualquer alteração posterior de código exige avaliar os testes afetados.

Não há necessidade de outro prompt de implementação P01 nem de ampliar o escopo técnico para resolver as referências sem fonte.

## 6. Main e limpeza

A recomendação continua sendo criar `main` a partir da linha do P01 após incorporar o encerramento documental e torná-la padrão antes de P02. A branch auxiliar `verification/p01-check-4ade523` contém o workflow de verificação, não uma nova implementação da aplicação.

Nenhuma limpeza foi autorizada ou executada nesta revisão. O inventário separa os recursos atuais dos candidatos; manter o laboratório funcional implica preservar seu volume, CA/trust stores e imagens em uso. O cache tem 6,906 GB totais, mas apenas 38,01 MB reclaimable na captura; não prometer liberar 6,9 GB. A aprovação para remover os recursos identificados permanece com o proprietário.

## 7. Fontes

- Execução final: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395>.
- Workflow isolado: <https://github.com/guiofsaints/rdv2-lab/blob/06bf3ce7d9ebc93aa88023e9facf1c5b2592710f/.github/workflows/p01-check-once.yml>.
- Fonte testada: <https://github.com/guiofsaints/rdv2-lab/tree/4ade52374031c1f3c30112370f8c38935ef9ffc7>.
- Relatório revisado: `artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT/RELATORIO-P01-CLOSEOUT.md` nessa fonte.
- Evidências: `artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT/{local-dev,local-closeout,f01-regression}/`.
- Código revisado: `platform/entry/nginx.conf`, `platform/local/entry-test.compose.yaml`, `tests/entry/headers_test.go`, `internal/platform/environment/environment.go`, `database/migrations/principals_test.go`, `ops/rdv2.sh` e `ops/evidence/p01-evidence.sh`.
- Registro original: <https://github.com/guiofsaints/rdv2-lab/blob/29afc61aca5cae6b6d8cb1515382369c2c46574b/docs/architecture/adr/README.md>.
- Primeira alegação de ADRs externos localizada: <https://github.com/guiofsaints/rdv2-lab/blob/6458c5bfd2c14415b852a62cee476b10f48599a4/docs/architecture/adr/0013-environment-identity-and-lifecycle.md>.
- Repetição no registro: <https://github.com/guiofsaints/rdv2-lab/blob/6458c5bfd2c14415b852a62cee476b10f48599a4/docs/architecture/adr/README.md>.
- Comparação de runtime e head de entrega: <https://github.com/guiofsaints/rdv2-lab/compare/ef1da3dd7e3da1ecdf231fed173662974f33cc31...4ade52374031c1f3c30112370f8c38935ef9ffc7>.
