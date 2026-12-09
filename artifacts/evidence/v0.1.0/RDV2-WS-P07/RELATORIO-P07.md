# Relatório RDV2-WS-P07 — Fundação GCP, acesso público autenticado e mecanismo de release

Data: 2026-12-09 (horários em Brasília, UTC-3). Prompt: RDV2-WS-P07 rev 1.0. Autor: Claude (Lead Engineer), para Gui.

## 1. Resultado

**Os 29 gates do P07 têm evidência e o veredito dos 47 checks exigidos é `PASS`.** Como você pediu, só declaro o P07 `verified` depois que você revisar o PR de fechamento e decidir a integração na `main`.

Nesta rodada fechei o que faltava (A14, A16, A17, A20, A22, A27 e A29). Os quatro digests do candidato `main-b825505bf6f3` foram relidos no Artifact Registry. Os ambientes de nuvem viraram registros e manifests reais com esses digests, e o API server do cluster aceitou os manifests num dry-run. A API do Vertex foi habilitada por IaC e o modelo foi confirmado só por metadados. A sonda do ciclo de vida rodou no `tmp-site` com a sua liberação das 18:15. Ela achou dois defeitos no descarte, que corrigi e confirmei numa segunda rodada.

Nada da aplicação RDV2 foi implantado ou promovido, nenhuma tag `v0.1.0` foi criada, nenhuma inferência paga rodou, o P08 não começou e nada foi destruído. A exceção autorizada por você às 16:51 é a página simples na `main` e o ambiente efêmero da branch, que estão no ar.

## 2. Identificadores

| Item | Valor |
| --- | --- |
| Repositório | `guiofsaints/rdv2-lab` (ID `1485075807`, privado) |
| `main` | `0c3d0d9` (PR #15 às 12:46, PR #16 às 15:47, PR #17 e a correção da página às 17:06 e 17:21, todos por fast-forward com o seu OK) |
| PR de fechamento | [PR #18](https://github.com/guiofsaints/rdv2-lab/pull/18) (branch `feat/rdv2-ws-p07-cloud-env-records`, código final `7b0c631`, mais um commit de documentos e evidências); integra só com o seu OK |
| Check completo hospedado | Verde no código final `7b0c631` ([run 48415104467](https://github.com/guiofsaints/rdv2-lab/actions/runs/48415104467): `check: OK`, `0 issues.`, `No vulnerabilities found.`), e também em `ce42153` e `4646dcf` |
| Projeto GCP | `tmp-site`, número `791811745515`, operador `super@platform.rocks` |
| Região e zona | `southamerica-east1`, `southamerica-east1-a`; Vertex AI em `us-central1` |
| Cluster | `rdv2-study`, GKE Standard zonal `1.36.4-gke.2377003`, um nó fixo `e2-standard-8` privado |
| Zona DNS | `rdv2.tmp.site`, delegada por quatro registros `NS` na Vercel |
| Borda e saída | IP da borda `34.8.40.144`; NAT reservado `34.151.243.10` |
| Registry | `southamerica-east1-docker.pkg.dev/tmp-site/rdv2` (privado). Candidato dos registros de nuvem: `main-b825505bf6f3` |
| Buckets | `rdv2-791811745515-tfstate` e `rdv2-791811745515-backups` |

## 3. O que existe na nuvem

São 74 recursos no state do OpenTofu (73 da fundação mais a API do Vertex AI, habilitada às 17:33 com o seu OK no cartão das 16:49). Fora do state, criados pelos controladores, ficam as partes do balanceador do Gateway, os discos dos volumes, regras de firewall do GKE e a deploy key do GitHub. Nenhum recurso anterior do projeto foi adotado, alterado ou removido.

Plataforma sincronizada pelo Argo CD a partir da `main`: Argo CD 3.6.4, External Secrets 2.15.0, KEDA 2.21.1, Keycloak 26.8.2 (realm `rdv2-ops`), Grafana 13.3.2 no pacote LGTM, Temporal UI 2.59.0, a camada de dados da `main` (Temporal 1.32.2 com PostgreSQL 16.16), a página da `main` e a página da branch. São 14 Applications em `Synced` e `Healthy`.

## 4. URLs e acesso

| Interface | URL | Login |
| --- | --- | --- |
| Página da `main` | https://main.rdv2.tmp.site | aberta (página estática) |
| Página da branch | https://pv-feat-rdv2-ws-p07-page-change-e9eeb73d57.rdv2.tmp.site | aberta (página estática) |
| Argo CD | https://argocd.rdv2.tmp.site | SSO `rdv2-ops` |
| Grafana | https://grafana.rdv2.tmp.site | SSO `rdv2-ops` |
| Temporal UI | https://temporal.rdv2.tmp.site | SSO `rdv2-ops` |
| Emissor (SSO) | https://sso.rdv2.tmp.site/auth/realms/rdv2-ops/.well-known/openid-configuration | público |
| Console do realm | https://keycloak-admin.rdv2.tmp.site/auth/admin/rdv2-ops/console/ | usuário e senha |
| Console master | https://keycloak-admin.rdv2.tmp.site/auth/admin/master/console/ | `rdv2-bootstrap-admin` |

Contas `gui` e `demo`, no grupo `rdv2-operators`. Por decisão sua (ADR-0015, emenda A1), o login é só usuário e senha, sem MFA, e o host de admin do Keycloak não tem IAP. Continuam valendo o bloqueio após 10 senhas erradas e o limite de 30 tentativas de login por minuto por endereço na borda. As senhas não aparecem aqui: a da `demo` está em `C:\Workspace\RDV2\p07\private\demo-password.txt` no C3P0, e a do `rdv2-bootstrap-admin` no Secret Manager (`rdv2-platform-keycloak-bootstrap-admin`).

## 5. Os 29 gates

| Gate | Estado | O que comprova |
| --- | --- | --- |
| P07-A01 | verificado | P06 verificado e integrado; repositório, `main` e checks conferidos |
| P07-A02 | verificado | Projeto `tmp-site` / `791811745515`, conta, billing, cotas e inventário anterior; alvo errado recusado antes de qualquer mudança |
| P07-A03 | verificado | ADR-0015 com as emendas A1 (sua decisão de login), A2 (revisão), A3 (varredura) e A4 (ambientes de nuvem, ciclo de vida e modelo) |
| P07-A04 | verificado | Estimativa de custo datada e envelope finito |
| P07-A05 | verificado | Bucket de state criado com guarda e conferido |
| P07-A06 | verificado | 74 recursos em applies revisados; um nó fixo observado |
| P07-A07 | verificado | Segundo plano sem mudanças, inclusive depois da API do Vertex; negativos da política de plano |
| P07-A08 | verificado | Federação sem chave usada pelo publicador real na `main` |
| P07-A09 | verificado | Identidades por namespace, sem chave e sem membro público |
| P07-A10 | verificado | A sonda A recebe o próprio segredo e a sonda B é negada pelo IAM |
| P07-A11 | verificado | Controladores nos digests fixados; 14 Applications sincronizadas; deploy key somente leitura |
| P07-A12 | verificado | Delegação e TLS público conferidos de fora |
| P07-A13 | verificado, com limite | Login de operador nas ferramentas e negativos anônimos; o papel de visualizador foi só avaliado na política |
| P07-A14 | verificado, com limite | Registros de nuvem com origem `https://<id>.rdv2.tmp.site`, issuer, recurso MCP e JWKS privado por namespace; seis fixtures negativas; hosts desconhecidos e caminhos de admin negados. Limite: o certificado interno da entry é do P08 |
| P07-A15 | verificado | Nó privado e políticas default-deny; fluxos cruzados dão timeout |
| P07-A16 | verificado, com limite | Topologia da plataforma realizada e inventariada; banco, Keycloak e Temporal de cada ambiente definidos no registro e no render, sem servidor compartilhado. Limite: só rodam quando o reconciliador do P08 criar um ambiente da aplicação |
| P07-A17 | verificado | Render real com os quatro digests de `main-b825505bf6f3`, sem nada pendente, determinístico; `main` e preview admitidos no dry-run do API server (11 objetos cada) |
| P07-A18 | verificado | Perfil de capacidade com o alocável observado; todos os cenários cabem |
| P07-A19 | verificado | Admissão recusa o excesso; na sonda, uma segunda preview e um segundo staging foram recusados sem criar nada |
| P07-A20 | verificado, com limite | Sonda no `tmp-site` em duas rodadas: recusas da `main`, admissão cheia recusada, staging criado, adotado e descartado, evidência gravada uma vez e relida antes de apagar, vaga liberada só depois da limpeza verificada. Os dois defeitos da rodada 1 foram corrigidos. Limite: o drain de um ambiente da aplicação (outbox e workflows) é do P08 |
| P07-A21 | verificado | Projetos do Argo CD como aplicados; nada com estado é podado |
| P07-A22 | verificado | Rollout, worker, KEDA com o principal só leitura e lock de migração no render admitido pelo servidor; o comportamento real do rollout é do P08 |
| P07-A23 | verificado | Promoção trancada pela janela de bloqueio da `main`; a publicação falha fechado |
| P07-A24 | verificado | Check completo e convenções verdes na `main` antes de cada candidato |
| P07-A25 | verificado | `main-b825505bf6f3` varrido, sem achado bloqueante, com proveniência e fatos no descritor; os quatro digests relidos no registry pelo C3P0 |
| P07-A26 | verificado | `PUBLICATION_READY=1` passa; tags imutáveis e retenção conferidas; exclusão desligada |
| P07-A27 | verificado | Inventário e custo; vaga de restauração; API do Vertex habilitada por IaC e `gemini-3.5-flash-lite` confirmado em `us-central1` só por metadados, sem inferência |
| P07-A28 | verificado | Plano de destruição passa a política; nada destruído |
| P07-A29 | verificado | Manifesto de checks com contagem testada, revisão com disposição por achado, runbook, ADRs e este relatório |

O manifesto `ops/evidence/p07/manifest.txt` lista 47 checks exigidos e o `checks.tsv` registra cada um. O comando `go run ./ops/rdv2infra evidence -lock infra/gcp/study/target.lock.json` dá o veredito: `PASS`, com 47 checks aprovados e nenhum bloqueado.

## 6. O que foi feito nesta rodada (depois do seu login das 16:44)

| Horário | Passo | Resultado |
| --- | --- | --- |
| 16:45 | Leitura dos quatro digests de `main-b825505bf6f3` no Artifact Registry, pelo C3P0 | Os quatro índices batem com o descritor; `main-5caf451449a4` intacto |
| 17:02–17:31 | Página na `main` e ambiente da branch (seu pedido das 16:51) | PR #17 e a correção do ConfigMap na `main`; vaga de preview reservada às 17:25; as duas páginas respondem 200 com TLS verificado às 17:31 |
| 17:32–17:36 | API do Vertex AI | Plano com 1 recurso a criar, política ok, apply às 17:33, segundo plano sem mudanças; metadados do modelo lidos sem inferência |
| 17:41 | Render real e dry-run no API server | `main` e preview com 11 objetos admitidos cada um (rc 0); staging recusado só por não existir o namespace, como esperado |
| 18:08–18:50 | `make check` completo hospedado | Verde em `ce42153` (run 48405637548) e em `4646dcf` (run 48407914518). Em `101e5eb` falhou só no lint (run 48412162524), corrigido em `7b0c631` |
| 18:15–18:54 | Sonda do ciclo de vida de nuvem (liberada no seu cartão das 18:15) | Rodada 1 passou, mas achou dois defeitos no descarte. Corrigi os dois (`101e5eb`), a rodada 2 passou numa execução só, e os dry-runs de antes da integração passaram |

### Modelo live (A27)

O Vertex AI respondeu GA em `us-central1` para `gemini-3.5-flash-lite`, `gemini-3.1-flash-lite` e `gemini-2.5-flash-lite`, e 404 em `southamerica-east1`. **Escolhi `gemini-3.5-flash-lite` em `us-central1`** (US$ 0,33 por milhão de tokens de entrada e US$ 2,75 de saída, fora do endpoint global, preço lido hoje). O registro tinha `gemini-2.5-flash-lite` no começo, mas a página de ciclo de vida do Vertex lista a aposentadoria dele em 2026-10-20, mesmo com os metadados ainda dizendo GA. Por isso troquei o modelo e deixei registrado que o metadado sozinho não prova que o modelo pode ser chamado. Nenhuma chamada de inferência foi feita, e nenhuma identidade tem papel no Vertex: a concessão ao worker da `main` e a primeira chamada medida são do P08. Os dados de inferência vão sair da região `southamerica-east1`.

### Ciclo de vida de nuvem (A20)

A sonda usou um ambiente de staging da página da `main` (`stg-0c3d0d95ccb0`), nunca a aplicação. Na rodada 1, no código `ce42153`, entre 18:17 e 18:38:

- **Proteção da `main`:** `teardown main` e `admit main main` foram recusados sem mudar nada.
- **Admissão:** uma segunda preview e um segundo staging foram recusados com "no free slot", e o ledger não mudou.
- **Criação e adoção:** o staging foi admitido, criado, respondeu 200 com TLS verificado e foi adotado pelo engine com os UIDs da Application e do namespace.
- **Descarte:** o engine fez fence, drain, parou os writers e gravou a evidência uma única vez no bucket, com releitura, antes de apagar. Depois removeu a Application e o namespace.
- **Onde travou:** o namespace ficou em `Terminating` por uns 13 minutos, porque o GKE segura o finalizer do NEG do Service enquanto o balanceador o usa. A espera era de 10 minutos, então o engine bloqueou o teardown e manteve a vaga reservada. Isso é o comportamento seguro. Ninguém removeu finalizer na mão.
- **Retomada:** depois que o GKE soltou o NEG, o mesmo evento retomou o teardown e liberou a vaga, e um evento repetido não teve efeito.

Dois defeitos apareceram. O `httproutes.json` da evidência saiu vazio, porque o fence apagava a rota antes do export. E uma retomada com o namespace ainda em `Terminating` receberia 409 do API server e reportaria resíduo sem esperar. As duas coisas estão corrigidas em `101e5eb`, com o teste `TestCloudTeardownResumesAHeldNamespace`.

A rodada 2 rodou no código corrigido, entre 18:41 e 18:53, com a encarnação 2. O descarte terminou numa execução só, de 265 segundos, esperando o namespace sair. A evidência `i2/httproutes.json` agora traz a rota. Depois das duas rodadas, a `main` e a página da branch continuam respondendo 200, as 14 Applications seguem `Synced`/`Healthy` e o ledger registra `released` 2 para o staging.

Às 18:54, antes da integração, rodei só dry-runs no servidor. Os renders do C3P0 agora são iguais aos do Linux, o render da `main` foi admitido, e as mudanças que o Argo CD vai sincronizar quando o PR entrar também passaram. São elas: a página responde 404 fora de `/`, os limites de namespace e o ajuste nos projetos. Quando o PR entrar, a página da `main` faz um rollout por causa do ConfigMap novo.

## 7. Revisão de erros, warnings e riscos

Erros encontrados nesta rodada, todos corrigidos e com teste:

- **Descarte de ambiente efêmero (achado pela sonda).** A rota não entrava na evidência, e uma retomada com o namespace preso em `Terminating` pelo NEG do GKE não esperava. Corrigido em `101e5eb` e confirmado ao vivo na rodada 2.
- **Lint no `make check` hospedado.** O staticcheck recusou uma condição negada na correção acima (run 48412162524). Reescrevi sem mudar o comportamento (`7b0c631`).

- **Página da `main` presa ao subir (17:06).** O gerador de ConfigMap do Kustomize não tinha namespace, então o volume apontava para um nome sem hash. Corrigido na `main` (`0c3d0d9`) com o teste `TestKustomizeGeneratorsShareTheNamespace`.
- **Renders diferentes no C3P0.** O checkout do Git para Windows usa CRLF, e o registro vai embutido no ConfigMap, então os bytes mudavam. O render agora normaliza para LF (`ce42153`, `TestRenderIgnoresCheckoutLineEndings`); os digests do C3P0 e do Linux passam a ser iguais.
- **Modelo aposentado.** `gemini-2.5-flash-lite` passou da data de aposentadoria no Vertex. Troquei para `gemini-3.5-flash-lite` (`4646dcf`). O render da `main` mudou só no registro embutido: agora `9fc831d5…`.
- **Falha de rede na publicação do candidato de `0c3d0d9`.** O `sum.golang.org` derrubou uma conexão ao compilar o scanner, antes de qualquer push. Uma nova tentativa passou, e a compilação do scanner agora tenta três vezes (`b5774f1`).
- **A página respondia qualquer caminho.** Com o próximo sync, tudo que não é `/` responde 404 (`73d621c`, `TestPageServesOnlyItself`).
- **O namespace da preview não tinha cota.** Os limites de ambiente efêmero agora vêm da `main` como segunda fonte da Application, para que uma branch não aumente nem remova a própria cota.

Warnings que ficaram e por quê:

- O dry-run da preview avisa que o namespace, criado pelo Argo CD, não tem a anotação `last-applied-configuration`. É esperado e não afeta nada.
- `page-preview.sh` e `page-lifecycle.sh` avisam que `environment-limits` ainda não está na `main`. O aviso some quando este PR entrar; então eu reaplico a preview para ela ganhar a cota (com o seu OK).
- Um host novo demora de 4 a 6 minutos para responder depois de criado, enquanto o balanceador é programado, e o namespace pode levar uns 13 minutos para sumir depois de apagado, pelo NEG. Os dois tempos estão no runbook.
- O check de conformidade offline usa os esquemas do Kubernetes 1.35.0, e o cluster está na 1.36.4. O dry-run no servidor é o que vale para a 1.36.

Riscos residuais:

- **Senha compartilhada com acesso de operador (decisão sua, A1).** Quem tem a senha da `demo` controla o cluster do estudo. Para reverter: trocar a senha, encerrar as sessões e seguir a rotação do ADR.
- **`main` sem proteção de branch.** O plano gratuito do GitHub não permite. A integração segue por fast-forward depois do seu OK.
- **Inferência fora da região.** O modelo só respondeu em `us-central1`.
- **Achados sem correção nas imagens.** 9 High do `busybox` 1.38.0 na web e 3 Medium do `busybox` 1.37.0 na entry, sem versão corrigida publicada. Revistos antes de qualquer promoção.
- **Proveniência sem assinatura.** A do BuildKit, ligada à run, mas sem assinatura (atestações do GitHub em repositório privado exigem Enterprise Cloud).
- **Limpeza do registry em dry-run.** O resultado só aparece com os logs de auditoria de acesso a dados do Artifact Registry ligados, o que precisa do seu OK. A exclusão continua desligada.
- **Rotas e namespaces.** Qualquer namespace com o rótulo de borda pode anexar uma rota a um host da zona. O reconciliador do P08 precisa ser o dono desse rótulo.
- **Endereço do cliente nos logs das ferramentas** vem do `X-Forwarded-For`, que o cliente pode prefixar. A referência confiável é o log do balanceador.
- **Temporal UI sem checagem de grupo.** Todo usuário do realm entra, mas as ações de escrita estão desligadas.
- **Nó único.** Um upgrade ou falha do nó derruba tudo por alguns minutos. É o envelope aprovado.

## 8. Custo e capacidade

Custo estimado: cerca de **US$ 453 por mês** (US$ 0,62 por hora) enquanto o cluster existir, a preços de tabela de `southamerica-east1`, sem impostos. Habilitar a API do Vertex não custa nada sem chamadas. As duas páginas pedem pouco (a da `main` usa 510m de CPU e 1296Mi de memória em requests junto com a camada de dados). O custo corre desde 03:25 de hoje; o faturamento real ainda não aparece no console e nenhum teto de gasto foi informado.

Admissão: 1 vaga para a `main` (nunca cedida), 1 preview, 1 staging e 1 restauração. A vaga de preview está com a página da branch desde 17:25.

## 9. Obrigações do P08

- O reconciliador de ambientes cria o banco, o Keycloak e o Temporal de cada ambiente, as ExternalSecrets, a HTTPRoute, as NetworkPolicies da aplicação e o certificado interno da entry, e passa a ser o dono do rótulo de borda.
- Implantar a aplicação na `main` e promover, demonstrar preview e staging da aplicação, mostrar o KEDA escalando o dispatcher de 0 a 1.
- Conceder `roles/aiplatform.user` ao worker da `main`, fazer a primeira chamada ao `gemini-3.5-flash-lite` dentro do orçamento do ADR-0011, registrar a tabela de preços e o primeiro uso, e reler a data de aposentadoria do modelo.
- Backup e restauração remotos, uma rotação de segredo, uma conta de visualizador com login real e a troca do admin temporário do Keycloak por um admin nomeado.

## 10. Limpeza (preciso da sua aprovação; nada foi removido)

Na nuvem e no cluster:

- O ambiente da página da branch `pv-feat-rdv2-ws-p07-page-change-e9eeb73d57` (Application, namespace e vaga de preview) e a branch `feat/rdv2-ws-p07-page-change`. A remoção passa pelo engine (`adopt-preview` e depois `close`), com evidência e liberação da vaga. Se você quiser manter a página no ar para mostrar, ela fica.
- O Secret `argocd-initial-admin-secret` no namespace `argocd`. O admin local do Argo CD já está desligado.
- A evidência da sonda em `gs://rdv2-791811745515-backups/evidence/stg-0c3d0d95ccb0/` (dois prefixos, 16 objetos, cerca de 74 KB). Recomendo manter, porque é evidência do A20.

No C3P0:

- `C:\Workspace\RDV2\p07\private\gui-initial-password.txt`, uma senha antiga que você já trocou. O `demo-password.txt` fica, porque é a senha ativa da conta de teste.
- `C:\Workspace\RDV2\p07\patches\realm-no-pkce-argocd-temporal.diff` e `C:\Workspace\RDV2\p07\tools\dl` (303 MB de downloads).
- Os planos salvos, as capturas e os logs de revisão em `artifacts/private/gcp/` do worktree, que ficam fora do Git. O ledger do engine em `artifacts/private/gcp/lifecycle/` fica, porque é o registro de quem é dono de cada ambiente.

No GitHub:

- A branch auxiliar `ci/rdv2-ws-p07-source-check`.
- As branches já integradas `feat/rdv2-ws-p07-gcp-foundation-release`, `chore/rdv2-ws-p07-follow-main`, `feat/rdv2-ws-p07-candidate-scan-provenance`, `feat/rdv2-ws-p07-main-page` e `fix/rdv2-ws-p07-page-configmap-namespace`.
- A branch substituída `feat/rdv2-ws-p07-cloud-environments` e a antiga `docs/rdv2-ws-p06-closeout-and-roadmap-status`.
- Depois da integração, a própria `feat/rdv2-ws-p07-cloud-env-records`.

No ambiente de trabalho na nuvem, que é descartável:

- O worktree `/tmp/p07-check`, o registry local `p07reg`, o builder `p07test`, a imagem `p07-entry-test`, o contêiner parado `kc-test`, os rascunhos em `/tmp` e os links `/c` e `/mnt/c`.

Vou perguntar uma única vez, num cartão, o que pode ser removido.

A limpeza final do estudo (`destroy-study`) não foi executada e não faz parte deste prompt.

## 11. Evidências

- Gates: `docs/delivery/acceptance.md`; checks: `ops/evidence/p07/manifest.txt` e `artifacts/evidence/v0.1.0/RDV2-WS-P07/checks.tsv`.
- Fechamento desta rodada: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/gates-closeout/` (`SUMMARY.md`, `a17-dryrun.txt`, `a17-facts.txt`, `vertex.txt`, `pages.txt`, `a20-probe.txt`).
- Candidatos: `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/candidate/`; integração do PR #16: `integration/integration-16.txt`.
- Modelo live: `cloud/finops/live-model-selection.md`.
- Check hospedado: `artifacts/evidence/v0.1.0/RDV2-WS-P07/hosted-check/`.
- Decisões: ADR-0015 (emendas A1 a A4) e ADR-0013 (emenda A4). Procedimento: `docs/operations/runbooks.md`, seções 9, 12 e 13. Render: `docs/platform/deployment-rendering.md`.
- Linha do tempo anterior da nuvem, revisão independente e plano de destruição: `cloud/SUMMARY.md`, `review/README.md`, `cloud/recovery-and-disposal/destroy-plan.txt`.

## 12. Como demonstrar

1. Abra https://main.rdv2.tmp.site e a página da branch: cada uma mostra a própria revisão.
2. Entre no Argo CD com a conta `demo`: as 14 Applications aparecem sincronizadas, incluindo `rdv2-main-page` e a da branch.
3. Para criar e descartar um ambiente efêmero de staging da `main`, no C3P0: `ops/gcp/page-lifecycle.sh staging <sha da main> apply`, depois `adopt-staging <sha>` e `dispose <sha> <id do evento>` (runbook, seção 13). O descarte grava a evidência no bucket antes de apagar e só então libera a vaga.
