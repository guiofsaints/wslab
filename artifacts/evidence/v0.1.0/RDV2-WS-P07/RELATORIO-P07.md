# Relatório RDV2-WS-P07 — Fundação GCP, acesso público autenticado e mecanismo de release

Data: 2026-12-09 (horários em Brasília, UTC-3). Prompt: RDV2-WS-P07 rev 1.0. Autor: Claude (Lead Engineer), para Gui.

## 1. Resultado

**Estado do P07: `implemented`, ainda não `verified`.** A fundação está aplicada no projeto `tmp-site`, as cinco interfaces respondem em HTTPS público com login, a revisão independente foi feita e corrigida, e o plano de destruição passa na política sem ter destruído nada. O P07 só vira `verified` quando os 29 gates passarem, e hoje 18 passam, 7 estão implementados com uma parte aberta, 1 está aberto (A17) e 3 estão bloqueados (A24 a A26).

O que falta, em três grupos:

1. **Publicação do candidato (A24, A25, A26 e metade do A08).** Depende da sua aprovação para integrar o PR na `main`. O prompt só permite publicar imagem a partir da `main` real.
2. **Definições de ambiente da aplicação na nuvem (A17 e a parte de nuvem de A14, A16, A20 e A22).** Os registros de ambiente e as entradas do render ainda trazem origem local, digests de fixture e valores `pending`. O render real precisa dos digests do candidato publicado, então esse bloco vem depois do grupo 1. Não foi adiado para o P08: continua sendo P07.
3. **Modelo live (parte do A27).** O modelo está proposto a partir da tabela pública de preços, sem chamada à API. Nenhuma inferência paga foi feita.

Nenhuma aplicação foi implantada, nenhuma tag `v0.1.0` foi criada, nada foi promovido e nada foi destruído.

## 2. Identificadores

| Item | Valor |
| --- | --- |
| Repositório | `guiofsaints/rdv2-lab` (ID `1485075807`, privado) |
| Branch de trabalho | `feat/rdv2-ws-p07-gcp-foundation-release` |
| Head do código | `de13bea` (último commit com código e documentos; os seguintes são só evidências e este relatório) |
| Head do PR (com evidências) | o head atual do PR #15 (este relatório faz parte dele) |
| Pull request | [PR #15](https://github.com/guiofsaints/rdv2-lab/pull/15), aberto, aguardando sua decisão |
| `main` | `77a9683` (inalterada) |
| Check completo hospedado | [run 48328204518](https://github.com/guiofsaints/rdv2-lab/actions/runs/48328204518) em `de13bea`, verde (`0 issues.` duas vezes, `No vulnerabilities found.`, `check: OK`) |
| Projeto GCP | `tmp-site`, número `791811745515`, operador `super@platform.rocks` |
| Região e zona | `southamerica-east1`, `southamerica-east1-a` |
| Cluster | `rdv2-study`, GKE Standard zonal `1.36.4-gke.2377003`, um nó fixo `e2-standard-8` privado |
| Zona DNS | `rdv2.tmp.site`, delegada por quatro registros `NS` na Vercel |
| Endereço da borda | `34.8.40.144` |
| Endereço de saída (NAT) | `34.151.243.10` (reservado, `rdv2-nat-ip`) |
| Registry | `southamerica-east1-docker.pkg.dev/tmp-site/rdv2` (privado, vazio) |
| Buckets | `rdv2-791811745515-tfstate` e `rdv2-791811745515-backups` |

## 3. O que existe na nuvem

São 73 recursos no state do OpenTofu: 16 APIs habilitadas; a rede (VPC, sub-rede, roteador e NAT com o IP reservado); a borda (IP global, Cloud Armor com quatro regras, política de TLS e certificado curinga); a zona DNS com três registros; o cluster GKE com o pool de um nó e a conta de serviço do nó; a federação do GitHub; 12 segredos com 13 concessões nominais; o registry; e o bucket de backups.

Fora do state, criados pelos controladores, há 32 objetos: as partes do balanceador do Gateway, os três discos dos volumes, três regras de firewall do GKE e a deploy key do GitHub. O bucket de state e os registros NS na Vercel ficam fora do plano de destruição de propósito, porque são passos seus.

Tudo o que o estudo criou tem o prefixo `rdv2` e o rótulo de dono. Nenhum recurso anterior do projeto foi adotado, alterado ou removido, e o inventário de antes da aplicação estava vazio para todos os tipos gerenciados.

Plataforma no cluster, sincronizada pelo Argo CD a partir do Git por uma deploy key somente leitura: Argo CD 3.6.4, External Secrets 2.15.0, KEDA 2.21.1, Keycloak 26.8.2 (realm `rdv2-ops`) com PostgreSQL 18.7, Grafana 13.3.2 no pacote LGTM 0.42.0, Temporal UI 2.59.0 e a camada de dados da `main` (Temporal 1.32.2 com PostgreSQL 16.16). São 12 Applications em `Synced` e `Healthy`.

## 4. URLs e acesso

| Interface | URL | Login | Resultado testado |
| --- | --- | --- | --- |
| Argo CD | https://argocd.rdv2.tmp.site | SSO `rdv2-ops` | Grupo `rdv2-operators` com papel admin. Sem login, a API responde 401. O `/api/webhook` responde 403 na borda |
| Grafana | https://grafana.rdv2.tmp.site | SSO `rdv2-ops` | Papel Admin da organização, sem ser admin do servidor. `/metrics` fechado, snapshots e dashboards públicos desligados |
| Temporal UI | https://temporal.rdv2.tmp.site | SSO `rdv2-ops` | Namespace `rdv2-main`. Sem login ou com token forjado, a API responde 401 |
| Emissor (SSO) | https://sso.rdv2.tmp.site/auth/realms/rdv2-ops/.well-known/openid-configuration | (público) | Descoberta responde 200; caminhos de admin e do realm `master` negados neste host |
| Console do realm | https://keycloak-admin.rdv2.tmp.site/auth/admin/rdv2-ops/console/ | usuário e senha | Operadores administram o realm `rdv2-ops` |
| Console master | https://keycloak-admin.rdv2.tmp.site/auth/admin/master/console/ | `rdv2-bootstrap-admin` | Você entrou às 09:58 |
| Aplicação | https://main.rdv2.tmp.site | (P08) | Responde 404, porque nenhuma release foi implantada |

Contas: `gui` e a conta compartilhada `demo`, as duas no grupo `rdv2-operators`. Por decisão sua (ADR-0015, emenda A1), o login é só usuário e senha, sem MFA e sem passos obrigatórios, e o host de admin do Keycloak não tem o login do Google na frente. Continuam valendo o bloqueio temporário após 10 senhas erradas (no máximo 5 minutos) e o limite de 30 tentativas de login por minuto por endereço na borda.

Onde estão as senhas, sem mostrá-las aqui:

- `demo`: arquivo `C:\Workspace\RDV2\p07\private\demo-password.txt` no C3P0. Para trocar, `ops/gcp/identity-admin.sh` com `USER=demo PASSWORD_FILE=<arquivo>` (runbook, seção 9).
- `rdv2-bootstrap-admin`: Secret Manager, segredo `rdv2-platform-keycloak-bootstrap-admin`. Leitura com `gcloud secrets versions access latest --secret rdv2-platform-keycloak-bootstrap-admin --project tmp-site`.
- Demais segredos (clientes OIDC, PostgreSQL, admin do Grafana): Secret Manager, nomes `rdv2-*`, com a rotação descrita no runbook. Nenhuma rotação foi exercitada no P07.

Limite do teste de papéis: o papel de visualizador foi avaliado na política viva do Argo CD (não pode sincronizar, apagar nem sobrescrever) e está preso por testes de configuração, mas não existe conta no grupo `rdv2-viewers` e ninguém entrou com esse papel.

Depois da troca do NAT e das regras novas na borda, nenhuma troca de código falhou. Os dois únicos erros 400 em chamadas de token foram o Argo CD tentando renovar uma sessão antiga que já tinha expirado no Keycloak, e nesse caso a pessoa só é mandada para um login novo. Ninguém fez um login novo pelo navegador depois da mudança. Se quiser fechar esse ponto, entre uma vez como `demo` em qualquer uma das ferramentas.

## 5. Gates

| Gate | Estado | Observação |
| --- | --- | --- |
| P07-A01 | verificado | P06 verificado e integrado; repositório, `main` e checks conferidos |
| P07-A02 | verificado | Projeto, número, conta, billing, cotas e inventário anterior; alvo errado recusado antes de qualquer mudança |
| P07-A03 | verificado | ADR-0015 com as emendas A1 (sua decisão) e A2 (revisão) |
| P07-A04 | verificado | Estimativa de custo datada e envelope finito |
| P07-A05 | verificado | Bucket de state criado pelo script com guarda e conferido com `--check` |
| P07-A06 | verificado | 73 recursos em applies revisados; um nó fixo observado |
| P07-A07 | verificado | Segundo plano sem mudanças; negativos da política de plano |
| P07-A08 | implementado | Condição de federação conferida na nuvem e testada; falta o primeiro token real do publicador, que vem depois da integração |
| P07-A09 | verificado | Identidades por namespace com acesso nominal, sem chave e sem membro público |
| P07-A10 | verificado | A sonda A recebe o próprio segredo e a sonda B é negada pelo IAM |
| P07-A11 | verificado | Controladores nos digests fixados, 12 apps sincronizadas, deploy key somente leitura |
| P07-A12 | verificado | Delegação e TLS público conferidos de fora |
| P07-A13 | verificado, com limite | Login de operador nas quatro ferramentas e negativos anônimos; o papel de visualizador foi só avaliado na política |
| P07-A14 | implementado | Hosts desconhecidos, caminhos de admin e `main` sem release falham fechado; faltam origem, issuer e recurso MCP de nuvem nos registros de ambiente |
| P07-A15 | verificado | Nó privado e políticas default-deny; o fluxo permitido conecta e três fluxos cruzados dão timeout |
| P07-A16 | implementado | Ferramentas e dados da `main` inventariados; faltam o banco e o IdP de produto de um ambiente em manifests de nuvem |
| P07-A17 | aberto | Render real com digests publicados e dry-run no API server; precisa do candidato |
| P07-A18 | verificado | Perfil de capacidade com o alocável observado; todos os cenários cabem |
| P07-A19 | verificado | Admissão recusa ou enfileira o excesso; ledger criado com a reserva da `main` |
| P07-A20 | implementado | Contrato de eventos do P06 e ledger serializado; faltam a ligação de nuvem do ciclo de vida e a sonda |
| P07-A21 | verificado | Projetos do Argo CD como aplicados; nada com estado é podado |
| P07-A22 | implementado | Rollout, worker, KEDA e lock de migração testados offline; falta o perfil de nuvem do A17 |
| P07-A23 | verificado | Promoção trancada pela janela de bloqueio da `main`; a publicação falha fechado |
| P07-A24 | bloqueado | Precisa da integração na `main` |
| P07-A25 | bloqueado | Registry vazio; precisa da integração |
| P07-A26 | bloqueado | Tags imutáveis e limpeza em dry-run conferidas; precisa do primeiro candidato |
| P07-A27 | implementado | Inventário, custo, pré-requisitos de backup e vaga de restauração; modelo live só proposto |
| P07-A28 | verificado | Plano de destruição de 73 recursos passa a política; nada destruído |
| P07-A29 | implementado | Manifesto de checks, revisão, documentos e este relatório; fecha junto com os gates acima |

O manifesto `ops/evidence/p07/manifest.txt` lista os 45 checks exigidos e o arquivo `checks.tsv` registra cada um. O comando `go run ./ops/rdv2infra evidence -lock infra/gcp/study/target.lock.json` dá o veredito: hoje `PARTIAL`, com 38 checks aprovados e 7 bloqueados (C12, C21, C24, C30 e C36 a C38).

## 6. Revisão independente e correções

Três revisores independentes leram o repositório, um por área: (a) alvo, IaC e capacidade, (b) exposição na internet, IAM e autenticação, (c) integridade de release e ciclo de vida. Foram 43 achados, cada um com uma disposição no registro da revisão. Os mais sérios e o que mudou:

- O Grafana servia `/metrics` sem login (967 KB de métricas internas). Fechado e conferido de fora.
- O Argo CD aceitava webhooks de Git sem segredo. O caminho `/api/webhook` agora responde 403 na borda, inclusive com maiúsculas ou letras codificadas.
- As trocas de token das ferramentas saíam por um endereço de NAT efêmero e contavam no limite de login. Um atacante podia banir esse endereço e derrubar o login de todos. O NAT agora tem endereço reservado e uma regra própria para essas trocas.
- A política de plano não via importações, um segundo pool de nós, Autopilot nem concessões fora do estudo. Agora recusa cada um desses casos, com testes negativos.
- `destroy.sh` lia uma listagem que falhou como "não existe" e não conseguiria terminar. Corrigido, sem ter sido executado contra a nuvem.
- A publicação do candidato aceitava qualquer registry e qualquer ID de release. Agora o descritor precisa bater com o alvo travado.
- A condição de federação do GitHub agora tem cinco cláusulas (repositório por ID, dono, branch `main`, evento `push` ou disparo manual, workflow exato) e a política recusa qualquer outra.

Na aplicação das correções na nuvem, o Google recusou a nova expressão da regra de limite de login ("Capture Groups are not allowed") depois de já ter aplicado o NAT e as duas regras anteriores. O limite antigo continuou valendo o tempo todo. A expressão foi corrigida, reaplicada e a política de plano passou a recusar esse padrão antes de qualquer apply.

Aplicação na nuvem, depois do seu OK no cartão das 11:30 (horário de Brasília):

| Horário | Passo | Resultado |
| --- | --- | --- |
| 11:30–11:32 | Primeiro apply | IP do NAT criado, NAT em modo manual, regras 900 e 950 no ar; regra 1000 recusada pelo Google |
| 11:43–11:44 | Segundo apply, só a regra 1000 | rc=0, as cinco regras conferidas |
| 11:47 | Checagens | 12 apps saudáveis; emissor alcançável de dentro do cluster; saída pelo IP do NAT; fluxo permitido conecta e três fluxos cruzados dão timeout |
| 11:52–11:55 | Realm `rdv2-ops` | Configuração, `demo` e `gui` iguais ao Git |
| 11:56 | Ledger de admissão | Criado com a reserva da `main` |
| 11:57 | Plano de destruição e segundo plano | 73 recursos, política ok, nada destruído; segundo plano sem mudanças |

## 7. Custo, capacidade e admissão

Custo estimado: cerca de **US$ 453 por mês** (aproximadamente US$ 0,62 por hora; US$ 448 fixos e uns US$ 5 variáveis) enquanto o cluster existir, a preços de tabela de `southamerica-east1`, sem impostos nem descontos. Cerca de 70 % é o nó fixo. Zerar o dispatcher não reduz esse valor. O custo corre desde 03:25 de hoje. O faturamento real ainda não aparece no console (atraso de até um dia) e nenhum teto de gasto foi informado.

Capacidade observada do nó: 7910 mCPU, 29074444 Ki de memória e 110 pods alocáveis. A fundação pede hoje 2934 mCPU e 7740 Mi. O perfil `config/cloud/gcp-study-capacity.yaml` dimensiona todos os cenários, inclusive o pior simultâneo, dentro de 85 % de CPU e 80 % de memória em requests.

Política de admissão: 1 vaga para a `main` (reserva permanente, nunca cedida a um preview), 1 preview, 1 staging e 1 restauração isolada. Pedido acima disso é recusado ou enfileirado antes de criar qualquer recurso. O ledger fica no bucket de backups (`control/admission-ledger.json`), com escrita condicionada à geração, e foi criado hoje às 11:56 com a reserva da `main`.

## 8. Candidato e proveniência

Ainda não existe imagem publicada. O workflow `publish-candidate` só roda na `main` (push ou disparo manual), usa federação sem chave e publica as quatro imagens com proveniência do BuildKit. Depois da integração, a primeira execução gera o candidato `main-<sha12>`, e eu confiro os digests no registry, o descritor com `PUBLICATION_READY=1` e o resultado do dry-run de limpeza.

## 9. Riscos residuais

- **Senha compartilhada com acesso de operador (decisão sua, A1).** Quem tem a senha da conta `demo` controla o cluster do estudo, inclusive a cópia da senha do admin master que está no cluster. Para reverter: trocar a senha, encerrar as sessões e rodar a rotação descrita no ADR.
- **`main` sem proteção de branch.** O plano gratuito do GitHub não permite. A integração continua sendo por fast-forward depois do seu OK.
- **Endereço do cliente nos logs das ferramentas.** As ferramentas leem o endereço do cabeçalho `X-Forwarded-For`, que um cliente pode prefixar. A referência confiável é o log do balanceador, e nenhuma regra da borda confia nesse cabeçalho.
- **Temporal UI sem checagem de grupo.** Qualquer usuário do realm `rdv2-ops` entra, mas as ações de escrita estão desligadas para todos.
- **Rotas e namespaces.** Qualquer namespace com o rótulo de borda pode anexar uma rota a um host da zona. O reconciliador de ambientes do P08 precisa ser o dono desse rótulo. Os namespaces `external-secrets`, `keda` e `rdv2-edge` não têm NetworkPolicy própria.
- **Limpeza do registry em dry-run.** Fica assim até o primeiro candidato mostrar que nenhum filho de um índice mantido seria apagado.
- **Restauração remota e rotação de segredos não exercitadas.** São do P08.
- **Nó único.** Um upgrade ou falha do nó derruba tudo por alguns minutos. É o envelope aprovado.

## 10. Próximos passos

1. Você decide a integração do PR na `main` (cartão nesta conversa). São dois fast-forwards sob a mesma aprovação: o head do PR e, em seguida, um commit que aponta o Argo CD para a `main`.
2. Eu publico o primeiro candidato a partir da `main` e fecho A08, A24, A25 e A26.
3. Eu escrevo os registros de ambiente de nuvem com os digests reais, estendo o render, faço o dry-run no API server e exercito o ciclo de vida com uma sonda que não é a aplicação (A14, A16, A17, A20, A22), em um segundo PR.
4. Confirmo o modelo live contra a API, sem inferência paga (A27).
5. Com os 29 gates passando, o P07 vira `verified` e o P08 pode começar.

## 11. Obrigações do P08

Implantar a aplicação na `main` e promover, demonstrar preview e staging na nuvem, executar o Vertex live dentro do orçamento do ADR-0011 e registrar o primeiro uso, mostrar o KEDA escalando o dispatcher de 0 a 1, fazer backup e restauração remotos, exercitar uma rotação de segredo, criar uma conta de visualizador e testar o papel com login real, e trocar o admin temporário do Keycloak por um admin nomeado.

## 12. Limpeza (preciso da sua aprovação, nada foi removido)

Na nuvem e no cluster:

- Secret `argocd-initial-admin-secret` no namespace `argocd`. O admin local do Argo CD já está desligado.

No C3P0:

- `C:\Workspace\RDV2\p07\private\gui-initial-password.txt`, uma senha antiga que você já trocou. O `demo-password.txt` fica, porque é a senha ativa da conta de teste.
- `C:\Workspace\RDV2\p07\patches\realm-no-pkce-argocd-temporal.diff`.
- `C:\Workspace\RDV2\p07\tools\dl`, com 303 MB de downloads das ferramentas.
- Os 8 planos salvos e as capturas brutas em `artifacts/private/gcp/` do worktree, que não têm segredos mas ficam fora do Git.

No GitHub:

- A branch auxiliar `ci/rdv2-ws-p07-source-check`.
- A branch antiga `docs/rdv2-ws-p06-closeout-and-roadmap-status`.

No ambiente de trabalho na nuvem, que é descartável:

- O worktree `/tmp/p07-check`, os rascunhos em `/tmp` (fontes baixadas para conferência e scripts de edição), o contêiner parado `kc-test` e os links `/c` e `/mnt/c`.

Vou perguntar uma única vez, no fechamento do P07, o que pode ser removido.

A limpeza final do estudo (`destroy-study`) não foi executada e não faz parte deste prompt.

## 13. Evidências

- Checks exigidos e resultados: `ops/evidence/p07/manifest.txt` e `artifacts/evidence/v0.1.0/RDV2-WS-P07/checks.tsv`.
- Preflight, custo e decisões: `artifacts/evidence/v0.1.0/RDV2-WS-P07/preflight/`.
- Linha do tempo da nuvem: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md`.
- Estado final: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/final-state/final-state.txt`.
- Correções da revisão na nuvem: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/review-fixes/review-fixes.txt`.
- Logins e sondas: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/sso-and-admin/`.
- Plano de destruição: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/recovery-and-disposal/destroy-plan.txt`.
- Inventário, custo e modelo live: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/finops/`.
- Revisão independente: `artifacts/evidence/v0.1.0/RDV2-WS-P07/review/README.md`.
- Check hospedado: `artifacts/evidence/v0.1.0/RDV2-WS-P07/hosted-check/`.
- Gates: `docs/delivery/acceptance.md`. Procedimento do operador: `docs/operations/runbooks.md`, seção 9. Decisões: ADR-0015.

## 14. Como demonstrar

Abra as quatro URLs da seção 4 e entre com a conta `demo`. No Argo CD aparecem as 12 Applications sincronizadas, no Grafana as fontes Loki, Prometheus, Tempo e Pyroscope, no Temporal UI o namespace `rdv2-main`. O procedimento completo do operador, do preflight ao plano de destruição, está em `docs/operations/runbooks.md`, seção 9.
