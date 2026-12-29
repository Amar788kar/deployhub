<div align="center">

# DeployHub

**Mini-plateforme de déploiement auto-hébergée**

Elle clone un dépôt GitHub, construit son image Docker, lance le conteneur et affiche les logs en direct.

<img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go" />
<img src="https://img.shields.io/badge/Chi-v5-00ADD8?style=for-the-badge" alt="Chi" />
<img src="https://img.shields.io/badge/PostgreSQL-18-4169E1?style=for-the-badge&logo=postgresql&logoColor=white" alt="PostgreSQL" />
<img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker" />
<img src="https://img.shields.io/badge/Angular-bientot-DD0031?style=for-the-badge&logo=angular&logoColor=white" alt="Angular" />

</div>

> **Ne pas exposer DeployHub sur Internet.** À partir du jour 2, l'API accède au socket Docker,
> ce qui donne pratiquement les droits root sur la machine.

## Avancement

| Jour | Contenu | État |
| --- | --- | --- |
| 1 | API Go : auth JWT, CRUD des projets, migrations, Docker Compose | fait |
| 2 | Moteur de déploiement : clone, build, run, logs WebSocket, rollback | à venir |
| 3 | Interface Angular | à venir |
| 4 | Webhook GitHub, Dockerfiles de prod, CI/CD GitHub Actions | à venir |
| 5 | Prometheus, Grafana, test de bout en bout, revue de sécurité, démo | à venir |

## Démarrage rapide

Prérequis : Docker avec Compose, `openssl`, `make`. Go 1.27 seulement pour développer hors Docker.

```bash
git clone https://github.com/Amar788kar/deployhub.git
cd deployhub
make env    # crée .env avec des secrets aléatoires et affiche le mot de passe admin
make up     # démarre PostgreSQL et l'API sur http://127.0.0.1:8080
curl http://127.0.0.1:8080/healthz
```

Commandes utiles : `make help`, `make test`, `make logs`, `make psql`, `make down`, `make reset` (efface la base).

## Structure

```
deployhub/
├── backend/
│   ├── cmd/api/                point d'entrée, routeur, arrêt propre
│   └── internal/
│       ├── auth/               bcrypt, JWT HS256, admin initial, middleware Bearer
│       ├── project/            modèle, validation, store pgx, handlers CRUD
│       ├── deployment/         modèle et statuts (moteur au jour 2)
│       ├── database/           pool pgx et migrations SQL versionnées embarquées
│       ├── config/             variables d'environnement
│       └── httpx/              erreurs JSON uniformes, logs slog
├── frontend/                   application Angular (jour 3)
├── deploy/                     fichiers de production (jour 4)
├── docker-compose.yml
├── .env.example
└── Makefile
```

## Configuration

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `DATABASE_URL` | (requis) | URL PostgreSQL. Compose la construit à partir des variables `POSTGRES_*` |
| `JWT_SECRET` | (requis) | Secret HS256, 32 caractères minimum |
| `JWT_TTL` | `12h` | Durée de validité d'un token |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | (vides) | Compte admin créé ou mis à jour au démarrage. Mot de passe de 12 caractères minimum |
| `HTTP_ADDR` | `:8080` | Adresse d'écoute |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error` |

Il n'y a pas d'inscription publique : le seul compte est celui de `ADMIN_EMAIL`.
Si `ADMIN_PASSWORD` change, le mot de passe est mis à jour au redémarrage suivant.

## API

Toutes les routes sauf `/healthz` et `/auth/login` demandent `Authorization: Bearer <token>`.

| Méthode | Route | Réponse |
| --- | --- | --- |
| GET | `/healthz` | `200 {"status":"ok","database":"up"}` ou `503` |
| POST | `/auth/login` | `200 {"access_token","token_type","expires_at"}` |
| GET | `/projects` | `200 [Project]` |
| POST | `/projects` | `201 Project` + en-tête `Location` |
| GET | `/projects/{id}` | `200 Project` |
| PUT | `/projects/{id}` | `200 Project` |
| DELETE | `/projects/{id}` | `204` |

Un projet : `name` (minuscules, chiffres, `-`), `repo_url` (`https://github.com/<owner>/<repo>` uniquement),
`branch` (`main` par défaut, noms dangereux refusés) et `container_port` (1 à 65535).

Toutes les erreurs ont la même forme :

```json
{"error": {"code": "validation_failed", "message": "invalid input", "fields": {"repo_url": "must be https://github.com/<owner>/<repo>"}}}
```

Codes : `bad_request` (400), `unauthorized` (401), `not_found` (404), `conflict` (409),
`validation_failed` (422), `internal_error` (500).

### Essayer avec curl

```bash
set -a; . ./.env; set +a
B=http://127.0.0.1:8080

TOKEN=$(curl -s -X POST $B/auth/login -H 'Content-Type: application/json' \
  -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .access_token)
H="Authorization: Bearer $TOKEN"

curl -s -X POST $B/projects -H "$H" -H 'Content-Type: application/json' \
  -d '{"name":"node-demo","repo_url":"https://github.com/Amar788kar/node-render-demo-","container_port":3000}'
curl -s $B/projects -H "$H"
curl -s -X PUT $B/projects/1 -H "$H" -H 'Content-Type: application/json' \
  -d '{"name":"node-demo","repo_url":"https://github.com/Amar788kar/node-render-demo-","branch":"main","container_port":8080}'
curl -s -X DELETE $B/projects/1 -H "$H" -w '%{http_code}\n'
```

## Base de données

Les migrations sont dans `backend/internal/database/migrations/NNNN_nom.up.sql`. Elles sont embarquées dans le binaire
et appliquées au démarrage, chacune dans sa transaction, sous un verrou consultatif PostgreSQL.
Les versions appliquées sont listées dans `schema_migrations`.

Tables : `users`, `projects`, `deployments` (statut `queued`, `building`, `running`, `failed` ou `stopped`), `deployment_logs`.

## Sécurité

- Mots de passe hachés avec bcrypt. Un login avec un e-mail inconnu prend le même temps qu'avec un mauvais mot de passe.
- JWT HS256 uniquement, avec émetteur et expiration obligatoires. `alg: none` et les autres algorithmes sont refusés.
- Corps JSON limités à 1 Mo, champs inconnus refusés.
- Les erreurs 500 ne renvoient aucun détail interne : la cause est seulement dans les logs.
- PostgreSQL et l'API n'écoutent que sur `127.0.0.1`.
- L'image de l'API est construite sur distroless et tourne avec un utilisateur non root.
