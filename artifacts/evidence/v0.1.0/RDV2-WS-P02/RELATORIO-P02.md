# Relatório RDV2-WS-P02: identidade, autorização e primeira capacidade de referência

Data: 2026-12-05 (horário de São Paulo; 2026-12-06 UTC)
Escopo: execução local (Docker Compose). Nada foi feito em GCP, registry, deploy remoto ou modelo de IA.

## 1. Resultado

**Estado: `implemented`, ainda não `verified`.**

Todos os critérios de produto (P02-A05 a P02-A17) têm evidência local reproduzível em dois ambientes:

- `local-dev`: armazenamento retido, reconstruído a partir das imagens do P01 neste sandbox;
- `local-verify`: armazenamento novo.

Dois itens impedem `verified`:

1. **`govulncheck` (A18).** O `make check` terminou com exit 2. A única etapa que falhou foi `govulncheck`, porque o sandbox não alcança `vuln.go.dev` (mesmo bloqueio do P01). Todas as outras etapas passaram:
   - golangci-lint: 0 issues;
   - testes Go, prettier, eslint e tsc;
   - registros, fronteira web e drift de geração;
   - fixtures e convenções.
2. **Proteção remota (A03).**
   - Rulesets: a API responde 403 ("Upgrade to GitHub Pro or make this repository public").
   - Branch protection: responde 403 para esta integração.
   - Configurações do repositório: o proxy do agente recusou a escrita, então merge commit e squash continuam habilitados.
   - `main` ainda não existe, e criá-la não estava autorizado.

   As convenções são aplicadas localmente (hooks e `make check-conventions`) e pelo workflow de validação `repository-conventions` no CI, mas não por proteção no servidor.

## 2. Repositório, branch e commits

- Repositório: <https://github.com/guiofsaints/rdv2-lab> (privado, `github:1485075807`).
- Branch: `feat/rdv2-ws-p02-identity-authorization`, criada a partir de `304864c` (P01 verificado). Push feito sem force.
- Commits (todos validados por commitlint e `make check-conventions`, com `Refs: RDV2-WS-P02`):

  | Commit | Mensagem |
  | --- | --- |
  | `ff6917c` | `chore(repo): enforce contribution and release conventions` (T01) |
  | `ea37acb` | `feat(identity): add per-environment Keycloak, JWT verification and tenant authority` |
  | `7d4228d` | `feat(contacts): add the customer-service GetContact capability and HTTP contract 0.2.0` |
  | `290a733` | `feat(web): sign in with keycloak-js and read a contact from the status page` |
  | `629dd90` | `test(security): add the reproducible P02 acceptance evidence procedure` |
  | (seguinte) | `docs(identity): record P02 evidence, ADR amendments and status` |

- Release local das evidências: `local-99be1dfe1b71`.
  - Construída a partir de `629dd90` com a árvore limpa.
  - Digest de conteúdo: `sha256:99be1dfe1b7176325cb753eb06c32150b1551c62ee716f89f0c2e10d840723fb`.
  - Os IDs de imagem são locais e não foram publicados.
- O clone no seu computador (`C:\Workspace\RDV2\rdv2-lab`) está em `ff6917c`. Para atualizar: `git pull` na mesma branch.

## 3. O que foi entregue

**Keycloak 26.8.2 por ambiente**

- Persistência em um banco próprio, `rdv2_identity`, com o papel `rdv2_keycloak`, isolado do banco da aplicação nos dois sentidos.
- O provisionamento é guardado e idempotente, e também atualizou o armazenamento retido do P01.
- Nomes: realm `rdv2-<env>`, cliente público `rdv2-web-<env>` (Code + PKCE S256) e audiência `rdv2-api-<env>` (mapper explícito).
- Issuer: `https://localhost:8443/auth/realms/rdv2-<env>`.
- A entrada TLS publica só `/auth/realms/` e `/auth/resources/`. O master realm, o console de administração e o console de conta ficam fechados.

**Validação de token em Go**

- RS256 com JWKS buscado sob demanda, com cache limitado, sobre TLS verificado (só a CA pública do projeto).
- Exige issuer exato, audiência da API, `exp`/`nbf`/`iat`, `typ=Bearer`, `azp` permitido e `sub`.
- Respostas: `401` com desafio Bearer; `503 identity_unavailable` quando a fonte de chaves está indisponível.

**Tenancy no servidor (`rdv2_tenancy`)**

- Memberships, ações (`contacts:read`, `contacts:read-sensitive`) e escopo de registro (`all`, `assigned`).
- São lidos do PostgreSQL a cada requisição e intersectados com o limite do cliente.

**Capacidade `customer-service`**

- Uma operação compartilhada, `GetContact`, exposta por fachada pública.
- Contrato 0.2.0 com três operações:
  - `GET /api/v1/auth/config` (público);
  - `GET /api/v1/me`;
  - `GET /api/v1/contacts/{contactId}`.
- O viewer não recebe a propriedade `email`.
- Todo caso inacessível retorna o mesmo `404 contact_not_found`.

**Web**

- keycloak-js 26.2.5 com tokens só em memória e callback em `/login/callback`.
- Refresh antes das chamadas, e uma "geração" que impede respostas tardias de restaurar dados depois de logout.
- A página de status ganhou login/logout, o subject, os memberships e a leitura de contato.

**`make seed ENV=<id> [SEED_FOREIGN=1]`**

- Reconcilia o realm, o cliente, 3 usuários sintéticos, os memberships e os contatos.
- Executar de novo não duplica nada, não troca senha e não reativa permissões revogadas.
- `SEED_FOREIGN=1` cria o realm apenas de identidade `rdv2-local-foreign`, usado no A09.

**Convenções (T01)**

- CONTRIBUTING, CHANGELOG, ADR-0014, commitlint, hooks, `make check-conventions`, `make check-release` e o workflow de CI de validação.

**Documentação atualizada**

- Status, índice de evidências, plano, README e ROADMAP.
- ADR-0004 A2, ADR-0005 A2 e o registro de ADRs.
- `identity-and-security.md`, `contracts.md`, `local-foundation.md` e `config/versions.lock.yaml`.
- Revisados sem alteração: `acceptance.md` e `traceability.md`, que descrevem metas do roadmap inteiro, sem estado por prompt.

## 4. Critérios de aceite

Caminhos relativos a `artifacts/evidence/v0.1.0/RDV2-WS-P02/`. `*/` vale para `local-dev/` e `local-verify/`. Procedimento: `ops/evidence/p02-evidence.sh <env>`, com 12 etapas, todas com exit 0 nos dois ambientes.

| ID | Resultado | Comando / evidência |
| --- | --- | --- |
| A01 | ok | Preflight, base `304864c` e reconstrução P01 (`local-dev/00-p01-reconstructed-baseline.txt`) |
| A02 | ok | `repository/04-make-check.txt` (convenções), `repository/05-check-conventions.txt` |
| A03 | **parcial** | Fixtures, hooks e CI ok (`repository/01`, `repository/02`); rebase-only, required check e linear history bloqueados (`repository/03-remote-enforcement.txt`) |
| A04 | ok | Fixtures de release e versão (`repository/02-convention-fixtures.txt`); nenhuma tag ou release criada |
| A05 | ok | `*/01-up.log`, `*/02-seed-idempotency.log` (2ª execução: 0 linhas criadas), `*/10-restart-persistence.log` (linha de ownership inalterada) |
| A06 | ok | `*/03-discovery-jwks.log`, `*/05-auth-boundary.log`, `*/07-entry-headers.log` (inclui as rotas do Keycloak) |
| A07 | ok | `*/08-e2e.log`: PKCE S256, redirect exato, state/nonce, refresh ok e falho, erro de callback, logout, reload, sem token no storage |
| A08 | ok | 21 casos inválidos assinados de forma independente (`internal/platform/identity`, em `repository/04-make-check.txt`) |
| A09 | ok | Token real do realm `rdv2-local-foreign` (Code + PKCE), válido no próprio verificador e rejeitado pela API com `401 invalid_token` |
| A10 | ok | Matriz de fixtures, `403` sem ação, mudança de política com o mesmo token, `/me` com 0, 1, N e seletor inválido |
| A11 | ok | Viewer sem `email` no corpo e no DOM; `404` idêntico para todos os casos inacessíveis |
| A12 | ok | Pool com `MaxConns=1`: alternância A→B→A, cancelamento, contexto vazio (`*/06-integration.log`) |
| A13 | ok | Fachada compartilhada; testes de arquitetura; Next sem credenciais de banco ou de administração |
| A14 | ok | Testes de contrato, drift de geração, RFC 9457 e 6750 pela entrada |
| A15 | ok | Resposta tardia após logout (com logout remoto falhando) não restaura dados; config bate com `/version` |
| A16 | ok | Rotação e chave desconhecida (unitário); queda real do Keycloak: cache quente ok, cache frio `503`, recuperação |
| A17 | ok | `traceparent` controlado em uma leitura permitida e em uma negada, com ambiente e release; redação com 0 marcadores (`*/09`, `*/11`) |
| A18 | **parcial** | Tudo ok exceto `govulncheck` (bloqueio de rede) |
| A19 | ok | Documentos e este relatório |

## 5. Ação necessária do proprietário

1. **Rodar o `make check` completo fora do sandbox**, como no P01. Pode ser localmente, com acesso a `vuln.go.dev`, ou em GitHub Actions pela mesma rota da branch auxiliar usada no P01, na cabeça desta branch.
2. **Decidir sobre a proteção remota:**
   - criar `main` a partir do head verificado e torná-la padrão;
   - em *Settings → General → Pull Requests*, desmarcar "Allow merge commits" e "Allow squash merging";
   - quando o plano permitir (GitHub Pro ou repositório público), exigir o check `repository-conventions` e histórico linear em `main`.

   Sem isso, A03 fica registrado como lacuna explícita.

## 6. Demonstração (local)

```bash
make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
```

1. Abra <https://localhost:8443>, clique em *Sign in* e entre como `tenant-a-operator`. *Read contact* mostra nome e email.
2. Saia e entre como `tenant-a-viewer`:
   - o mesmo contato aparece sem email;
   - `c0a00002-0000-4000-8000-000000000002` e `c0b00001-0000-4000-8000-000000000001` mostram "Contact not found or not available to you."
3. Entre como `tenant-b-operator`: os contatos do tenant A mostram a mesma mensagem.
4. *Sign out* limpa a sessão local e encerra a sessão SSO no Keycloak.
5. Telemetria: veja `docs/engineering/local-foundation.md#identity-and-the-reference-contact-read-p02`. A consulta `jq` mostra `customer_service.GetContact` com `rdv2.authz.outcome`.

As senhas de teste ficam em `artifacts/private/environments/<env>/identity-fixtures/<usuário>` (fora do Git). Não copie seus valores para chats ou relatórios. Para usar o navegador do Windows, importe `artifacts/private/ca/rootCA.pem` como no P01.

## 7. Limitações e observações

- O logout encerra a sessão SSO e limpa os tokens locais, mas não revoga access tokens já emitidos (expiram em 300 s).
- `make up` não cria o realm; isso é feito pelo `make seed`. A API sobe sem esperar o Keycloak e busca as chaves sob demanda.
- O realm estrangeiro do A09 é apenas de identidade e roda no mesmo Keycloak do ambiente selecionado. Ele simula um segundo ambiente, mas não é um ambiente completo.
- A atualização inicial do armazenamento retido (provisionamento do banco de identidade e migração v1→v2) aconteceu antes da execução registrada. O log `local-dev/01-up.log` mostra a reexecução idempotente ("verifying"). A preservação da linha de ownership do P01 está em `local-dev/10-restart-persistence.log`. O primeiro bootstrap completo está registrado em `local-verify`.
- O `local-dev` deste sandbox foi reconstruído a partir das imagens de `304864c`, porque os volumes do P01 não sobrevivem entre sessões. Não é o volume original do seu ambiente.
- Achado pré-existente (P01): `tests/entry/headers_test.go` tem dois `errcheck` que o `make check` não vê, por causa da build tag `entry`. Não foi alterado.
- Fora de escopo: MCP (P03), workflow e outbox (P04), nuvem (P07/P08). Nenhuma operação além de `GetContact` foi criada.

## 8. Limpeza (somente com sua aprovação)

| Caminho | Finalidade |
| --- | --- |
| Volume `rdv2-local-verify_pgdata` | Alvo de armazenamento novo do P02 |
| `/home/user/rdv2-p01-baseline` (worktree) | Reconstrução das imagens P01 |
| `/tmp/c1tree`, `/tmp/c2tree`, `/tmp/c*.txt` | Verificação isolada dos commits e mensagens |
| `tests/e2e/test-results/` | Saídas do Playwright (ignorado pelo Git) |

Nada foi apagado. O ambiente `rdv2-local-dev` fica rodando. O P03 não foi iniciado.
