<div align="center">

# DeployHub

**Mini-plateforme de déploiement auto-hébergée**

Elle clone un dépôt GitHub, construit son image Docker, lance le conteneur et affiche les logs en direct.

<a href="https://github.com/Amar788kar/deployhub/actions/workflows/ci.yml"><img src="https://github.com/Amar788kar/deployhub/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI" /></a>
<img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go" />
<img src="https://img.shields.io/badge/Chi-v5-00ADD8?style=for-the-badge" alt="Chi" />
<img src="https://img.shields.io/badge/PostgreSQL-18-4169E1?style=for-the-badge&logo=postgresql&logoColor=white" alt="PostgreSQL" />
<img src="https://img.shields.io/badge/Docker_SDK-moby-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker" />
<img src="https://img.shields.io/badge/WebSocket-logs_live-010101?style=for-the-badge" alt="WebSocket" />
<img src="https://img.shields.io/badge/Angular-22-DD0031?style=for-the-badge&logo=angular&logoColor=white" alt="Angular" />
<img src="https://img.shields.io/badge/Angular_Material-M3-3F51B5?style=for-the-badge" alt="Angular Material" />

</div>

<p align="center">
  <img src="docs/screenshots/dashboard.png" alt="Tableau de bord DeployHub, thème sombre" width="900" />
</p>

> **Ne pas exposer DeployHub sur Internet.** L'API accède au socket Docker,
> ce qui donne pratiquement les droits root sur la machine. Voir [Sécurité](#sécurité).

## Avancement

| Jour | Contenu | État |
| --- | --- | --- |
| 1 | API Go : auth JWT, CRUD des projets, migrations, Docker Compose | fait |
| 2 | Moteur de déploiement : clone, build, run, sonde, logs WebSocket, rollback, reprise | fait |
| 3 | Interface Angular : connexion, tableau de bord, projets, déploiement, rollback, logs en direct | fait |
| 4 | Webhook GitHub signé, images de production, `docker-compose.prod.yml`, CI/CD GitHub Actions (Trivy, GHCR) | fait |
| 5 | Prometheus, Grafana, test de bout en bout, revue de sécurité, démo | à venir |

## Démarrage rapide

Prérequis : Docker avec Compose, `openssl`, `make`. Go 1.27 seulement pour développer hors Docker.

```bash
git clone https://github.com/Amar788kar/deployhub.git
cd deployhub
make env    # crée .env avec des secrets aléatoires et affiche le mot de passe admin
make up     # crée le réseau deployhub-apps, démarre PostgreSQL et l'API sur http://127.0.0.1:8080
curl http://127.0.0.1:8080/healthz
```

Puis l'interface (Node 22.22.3+, 24.15+ ou 26+) :

```bash
make front-install   # npm ci dans frontend/
make front-dev       # http://127.0.0.1:4200, connexion avec ADMIN_EMAIL / ADMIN_PASSWORD de .env
```

Commandes utiles : `make help`, `make test` (Go et Angular), `make logs`, `make psql`, `make down`, `make reset` (efface la base).

Le dépôt à déployer doit avoir un `Dockerfile` à sa racine, et l'application doit écouter en HTTP
sur `container_port`.

## Comment marche un déploiement

```
POST /projects/{id}/deployments  ->  202, statut "queued"
        |
   worker libre (pool de DEPLOY_WORKERS goroutines, file dans PostgreSQL)
        |
   "building" : clone de la branche (go-git, profondeur 1, sans sous-modules)
                -> docker build du Dockerfile (limites CPU/mémoire, BUILD_TIMEOUT)
                -> démarrage du nouveau conteneur (port hôte choisi par Docker)
                -> sonde HTTP jusqu'à une réponse < 500 (HEALTH_TIMEOUT)
        |
   "running" : le nouveau conteneur remplace l'ancien, qui passe "stopped" puis est supprimé
   "failed"  : le nouveau conteneur est supprimé, l'ancien continue de tourner
```

- **Un seul déploiement actif par projet** : un deuxième `POST` pendant un `queued` ou `building` répond `409`.
  Des projets différents se déploient en parallèle.
- **Rollback** : `POST /deployments/{id}/rollback` relance l'image d'un déploiement passé (`stopped`)
  sans cloner ni reconstruire, avec les mêmes étapes de démarrage et de sonde.
- **Redémarrage de l'API** : un déploiement `building` coupé passe `failed` (son conteneur à moitié démarré est supprimé),
  les `queued` reprennent, les `running` dont le conteneur a disparu passent `failed`,
  et les conteneurs DeployHub orphelins sont supprimés.
- **Nettoyage** : chaque clone est fait dans un dossier temporaire supprimé à la fin, et les restes d'un crash sont effacés au démarrage.
- **Suppression d'un projet** : ses conteneurs sont arrêtés et supprimés (`409` si un déploiement est en cours).

## Structure

```
deployhub/
├── backend/
│   ├── cmd/api/                point d'entrée, routeur, arrêt propre
│   └── internal/
│       ├── auth/               bcrypt, JWT HS256, admin initial, middleware Bearer
│       ├── project/            modèle, validation, store pgx, handlers CRUD
│       ├── deployment/         moteur : workers, statuts, rollback, reprise, logs, WebSocket
│       │   ├── ports.go        interfaces Store, Docker, Cloner, Prober (simulées dans les tests)
│       │   ├── docker.go       implémentation avec le SDK officiel github.com/moby/moby/client
│       │   └── source.go       clone go-git, contexte tar, sonde HTTP
│       ├── database/           pool pgx et migrations SQL versionnées embarquées
│       ├── webhook/            POST /webhooks/github : HMAC, filtre push et branche, dédoublonnage
│       ├── config/             variables d'environnement
│       └── httpx/              erreurs JSON uniformes, logs slog
├── frontend/                   application Angular 22 (standalone, signals, TypeScript strict)
│   ├── src/app/core/           client API, auth JWT (guard, interceptor), flux WebSocket, validateurs
│   ├── src/app/pages/          connexion, tableau de bord, formulaire, projet, déploiement
│   ├── src/app/shared/         badge de statut, états vide/chargement/erreur, dialogue, icônes
│   ├── proxy.conf.json         proxy de dev /api -> 127.0.0.1:8080 (WebSocket incluse)
│   └── DESIGN.md               direction visuelle, tokens, règles
│   ├── Dockerfile              build Node puis Nginx non root (port 8080), healthcheck
│   └── nginx/                  SPA, proxy /api (WebSocket comprise), en-têtes de sécurité, logs sans query string
├── .github/workflows/ci.yml    lint, tests, build ; sur main : images, Trivy, GHCR
├── docs/screenshots/           captures de l'interface
├── scripts/                    gen-env.sh (secrets), webhook-test.sh (push signé en local)
├── docker-compose.yml          développement (API publiée sur 127.0.0.1:8080)
├── docker-compose.prod.yml     production (images GHCR, seul le frontend publie un port)
├── .env.example
└── Makefile
```

## Interface

<table>
  <tr>
    <td><img src="docs/screenshots/project.png" alt="Page projet : déploiement en ligne et historique" /></td>
    <td><img src="docs/screenshots/deployment-live.png" alt="Logs en direct d'un déploiement" /></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/rollback.png" alt="Confirmation d'un rollback" /></td>
    <td><img src="docs/screenshots/dashboard-light.png" alt="Tableau de bord, thème clair" /></td>
  </tr>
</table>

<p align="center">
  <img src="docs/screenshots/mobile-dashboard.png" alt="Tableau de bord sur mobile" width="220" />
  <img src="docs/screenshots/mobile-project.png" alt="Page projet sur mobile" width="220" />
  <img src="docs/screenshots/mobile-deployment.png" alt="Logs sur mobile" width="220" />
</p>

| Page | Route | Ce qu'elle fait |
| --- | --- | --- |
| Connexion | `/login` | Formulaire validé, message si la session a expiré, retour à la page demandée après connexion |
| Tableau de bord | `/` | Résumé (en ligne, en cours, en échec), tableau des projets avec statut, URL et dernier déploiement |
| Formulaire | `/projects/new`, `/projects/:id/edit` | Mêmes règles de validation que l'API, erreurs 422 affichées sous chaque champ, 409 sur le nom |
| Projet | `/projects/:id` | Bouton Déployer, version en ligne, historique, rollback avec confirmation, suppression |
| Déploiement | `/deployments/:id` | Logs en direct par WebSocket, défilement automatique désactivable, reconnexion automatique |

Détails techniques :

- **Angular 22**, composants standalone, `OnPush`, signals et `rxResource`, TypeScript strict, Angular Material (M3) avec un thème sur mesure.
- **Auth** : le JWT est gardé dans `localStorage` avec sa date d'expiration. Un interceptor l'ajoute aux appels `/api/*`,
  et un 401 déconnecte et renvoie vers `/login`. Le guard protège toutes les pages sauf la connexion.
  La redirection après connexion n'accepte que les chemins internes.
- **Logs** : le client se connecte à `/api/deployments/{id}/logs/ws?access_token=...&after=<dernier id>`.
  Après une coupure, il se reconnecte avec un délai croissant (1 s à 15 s) et reprend après la dernière ligne reçue,
  sans perte ni doublon. Il reconnecte tout de suite après un `1013` et s'arrête quand le serveur envoie `final`.
- **Rafraîchissement** : le tableau de bord et la page projet se rechargent toutes les 2 à 3 s pendant un déploiement,
  toutes les 15 à 20 s sinon, et seulement quand l'onglet est visible.
- **Thèmes** : sombre par défaut, clair ou système, via le bouton de la barre du haut. La couleur est réservée aux statuts
  (voir [frontend/DESIGN.md](frontend/DESIGN.md)).
- **Polices** : Geist et JetBrains Mono, servies par l'application (aucune requête externe). Les icônes sont des SVG
  Material Symbols générés au build (`npm run icons`), seules celles utilisées sont embarquées.
- **Tests** : Vitest (`make test-front`) pour le flux WebSocket (reconnexion, doublons, fin), les validateurs,
  l'interceptor, le guard et les formats de date.

En production, l'image `deployhub-frontend` sert l'interface avec Nginx et transmet `/api/` à l'API en retirant le
préfixe, WebSocket comprises, sur la même origine (voir [Production](#production)).

## Configuration

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `DATABASE_URL` | (requis) | URL PostgreSQL. Compose la construit à partir des variables `POSTGRES_*` |
| `JWT_SECRET` | (requis) | Secret HS256, 32 caractères minimum |
| `JWT_TTL` | `12h` | Durée de validité d'un token |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | (vides) | Compte admin créé ou mis à jour au démarrage. Mot de passe de 12 caractères minimum |
| `HTTP_ADDR` | `:8080` | Adresse d'écoute |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error` |
| `GITHUB_WEBHOOK_SECRET` | (vide) | Secret du webhook GitHub, 20 caractères minimum. Vide : `POST /webhooks/github` répond `404` |
| `ALLOWED_ORIGINS` | (vide) | Autres origines autorisées pour la WebSocket, séparées par des virgules (ex. `localhost:4200`) |
| `DOCKER_GID` | (requis par Compose) | Groupe du socket Docker (`stat -c %g /var/run/docker.sock`), rempli par `make env` |
| `DEPLOY_WORKERS` | `2` | Taille du pool de workers (1 à 32) |
| `APPS_PUBLIC_HOST` | `localhost` | Hôte utilisé dans l'URL renvoyée pour chaque app |
| `APPS_BIND_IP` | `127.0.0.1` | Interface de l'hôte où les ports des apps sont publiés |
| `APPS_NETWORK` | `deployhub-apps` | Réseau Docker des apps |
| `PROBE_VIA_NETWORK` | `false` (`true` dans Compose) | Sonder les apps par leur nom de conteneur plutôt que par le port hôte |
| `CLONE_TIMEOUT` / `BUILD_TIMEOUT` / `HEALTH_TIMEOUT` | `2m` / `10m` / `60s` | Délais maximum du clone, du build et de la première réponse |
| `APP_MEMORY_MB` / `APP_CPUS` / `APP_PIDS_LIMIT` | `512` / `1` / `256` | Limites de chaque conteneur d'app |
| `BUILD_MEMORY_MB` / `BUILD_CPUS` | `2048` / `2` | Limites des étapes du build |
| `MAX_CONTEXT_MB` | `500` | Taille maximum du dépôt envoyé à Docker |
| `DEPLOY_WORK_DIR` | `$TMPDIR/deployhub` | Dossier des clones temporaires |

## API

Toutes les routes sauf `/healthz`, `/auth/login` et `/webhooks/github` demandent `Authorization: Bearer <token>`.
Le webhook est authentifié par sa signature HMAC.

| Méthode | Route | Réponse |
| --- | --- | --- |
| GET | `/healthz` | `200 {"status":"ok","database":"up"}` ou `503` |
| POST | `/auth/login` | `200 {"access_token","token_type","expires_at"}` |
| GET | `/projects` | `200 [Project]` |
| POST | `/projects` | `201 Project` + en-tête `Location` |
| GET | `/projects/{id}` | `200 Project` |
| PUT | `/projects/{id}` | `200 Project` |
| DELETE | `/projects/{id}` | `204`, arrête et supprime ses conteneurs. `409` si un déploiement est en cours |
| POST | `/projects/{id}/deployments` | `202 Deployment` (`queued`). `409` si un déploiement est déjà actif |
| GET | `/projects/{id}/deployments?limit=50` | `200 [Deployment]`, du plus récent au plus ancien |
| GET | `/deployments/{id}` | `200 Deployment` |
| GET | `/deployments/{id}/logs?after=0&limit=1000` | `200 [Log]` |
| POST | `/deployments/{id}/rollback` | `202 Deployment`. `409` si c'est déjà le déploiement actif, `422` si l'image n'existe plus ou si le déploiement n'a jamais tourné |
| GET (WebSocket) | `/deployments/{id}/logs/ws?after=0` | flux d'événements, voir ci-dessous |
| POST | `/webhooks/github` | voir [Webhook GitHub](#webhook-github) |

Un projet : `name` (minuscules, chiffres, `-`), `repo_url` (`https://github.com/<owner>/<repo>` uniquement),
`branch` (`main` par défaut, noms dangereux refusés) et `container_port` (1 à 65535).

Un déploiement : `id`, `project_id`, `status` (`queued`, `building`, `running`, `failed`, `stopped`), `commit_sha`,
`image_tag`, `rollback_of`, `container_name`, `host_port`, `url`, `error`, `created_at`, `started_at`, `finished_at`.

Toutes les erreurs ont la même forme :

```json
{"error": {"code": "validation_failed", "message": "invalid input", "fields": {"repo_url": "must be https://github.com/<owner>/<repo>"}}}
```

Codes : `bad_request` (400), `unauthorized` (401), `not_found` (404), `conflict` (409),
`validation_failed` (422), `internal_error` (500).

### WebSocket des logs

Un navigateur ne peut pas envoyer d'en-tête `Authorization` sur une WebSocket :
le token peut aussi être passé en `?access_token=<token>`. L'API ne journalise jamais la query string.

Le serveur envoie d'abord les lignes déjà enregistrées dont l'id est supérieur à `after`, puis les nouvelles, en JSON :

```json
{"type":"log","log":{"id":42,"deployment_id":5,"stream":"build","line":"Step 3/9 : RUN npm ci","created_at":"..."}}
{"type":"status","status":"running","deployment":{...},"final":true}
```

Quand `final` vaut `true`, le déploiement est terminé et le serveur ferme avec le code `1000`.
Un client trop lent est fermé avec le code `1013` : il se reconnecte avec `?after=<dernier id reçu>`.

### Essayer avec curl

```bash
set -a; . ./.env; set +a
B=http://127.0.0.1:8080

TOKEN=$(curl -s -X POST $B/auth/login -H 'Content-Type: application/json' \
  -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .access_token)
H="Authorization: Bearer $TOKEN"

# Projet (la branche "deployhub" de ce dépôt contient un Dockerfile)
P=$(curl -s -X POST $B/projects -H "$H" -H 'Content-Type: application/json' \
  -d '{"name":"node-demo","repo_url":"https://github.com/Amar788kar/node-render-demo-","branch":"deployhub","container_port":3000}' | jq -r .id)

# Déploiement, puis logs en direct (curl 8.11 ou plus récent)
D=$(curl -s -X POST $B/projects/$P/deployments -H "$H" | jq -r .id)
curl -sN "ws://127.0.0.1:8080/deployments/$D/logs/ws?access_token=$TOKEN"

# État et URL de l'app
curl -s $B/deployments/$D -H "$H" | jq '{status, url, image_tag, error}'
curl -s "$(curl -s $B/deployments/$D -H "$H" | jq -r .url)"

# Historique, logs en JSON, rollback vers un ancien déploiement
curl -s $B/projects/$P/deployments -H "$H" | jq '.[] | {id, status, image_tag}'
curl -s "$B/deployments/$D/logs?after=0" -H "$H" | jq -r '.[].line'
curl -s -X POST $B/deployments/<ancien_id>/rollback -H "$H"
```

## Webhook GitHub

Un `git push` sur la branche suivie par un projet lance son déploiement.

Fonctionnement de `POST /webhooks/github` (`backend/internal/webhook`) :

1. Le corps est lu (5 Mo maximum), puis `X-Hub-Signature-256` est vérifié **avant tout le reste** :
   HMAC-SHA256 du corps brut avec `GITHUB_WEBHOOK_SECRET`, comparé en temps constant (`hmac.Equal`). Sinon `401`.
2. `X-GitHub-Event` : `ping` répond `200 {"status":"pong"}`, tout autre événement que `push` répond `202 ignored`.
3. Les push de tags et les suppressions de branche sont ignorés (`202 ignored`).
4. `X-GitHub-Delivery` est enregistré dans `webhook_deliveries` (insertion atomique). Une livraison déjà vue répond
   `200 {"status":"duplicate"}` sans rien déployer, même si deux copies arrivent en même temps.
   Les identifiants de plus de 30 jours sont purgés.
5. Chaque projet dont le dépôt (casse, `.git` et `/` final ignorés) **et** la branche correspondent reçoit un déploiement :
   `202 {"status":"queued","deployments":[12]}`. Un projet qui a déjà un déploiement en cours est listé dans `skipped`.
6. Sur une erreur serveur, la livraison est oubliée pour que la relivraison de GitHub puisse réussir.

### Configurer le webhook sur GitHub

1. `GITHUB_WEBHOOK_SECRET` est créé par `make env`. Sur une installation existante : `openssl rand -hex 32`,
   à ajouter dans `.env`, puis `make up`.
2. Dans le dépôt déployé : **Settings > Webhooks > Add webhook**.
   - Payload URL : `https://<votre-hôte>/api/webhooks/github` (derrière le frontend) ou `.../webhooks/github` (API directe).
   - Content type : `application/json`.
   - Secret : la valeur de `GITHUB_WEBHOOK_SECRET`.
   - Événements : **Just the push event**.
3. GitHub envoie un `ping` : la livraison doit afficher `200`.

GitHub doit pouvoir joindre l'URL. **N'exposez pas DeployHub entier pour autant** : n'ouvrez que ce chemin, par exemple
avec un reverse proxy ou un tunnel qui ne transmet que `POST /api/webhooks/github`.

### Tester le webhook en local

`scripts/webhook-test.sh` envoie un vrai push signé avec le secret de `.env`, sans rien exposer :

```bash
make up                                   # API de dev sur 127.0.0.1:8080, avec GITHUB_WEBHOOK_SECRET
# créez un projet pour Amar788kar/node-render-demo-, branche deployhub (interface ou curl)
scripts/webhook-test.sh                   # 202 {"status":"queued","deployments":[...]}
scripts/webhook-test.sh -d mon-id-1       # 202 : premier envoi de cette livraison
scripts/webhook-test.sh -d mon-id-1       # 200 {"status":"duplicate"}
scripts/webhook-test.sh -b main           # 202 ignored : aucun projet ne suit cette branche
scripts/webhook-test.sh -e pull_request   # 202 ignored : seul push est traité
GITHUB_WEBHOOK_SECRET=faux-secret-faux-secret scripts/webhook-test.sh   # 401
# stack de production : -u http://127.0.0.1:8080/api/webhooks/github
```

Options : `-u` URL, `-r owner/repo`, `-b` branche, `-d` identifiant de livraison, `-e` événement. Le secret passe par
l'environnement, jamais par la ligne de commande.

## Production

### Images

| Image | Base | Utilisateur | Healthcheck |
| --- | --- | --- | --- |
| `ghcr.io/amar788kar/deployhub-api:<sha>` | `gcr.io/distroless/static-debian13:nonroot` (pas de shell) | `nonroot` (65532) | `/api healthcheck` appelle `GET /healthz` |
| `ghcr.io/amar788kar/deployhub-frontend:<sha>` | `nginxinc/nginx-unprivileged:1.31-alpine` | `nginx` (101), port 8080 | `wget` sur `/healthz` |

Les deux Dockerfiles sont multi-stage (build Go ou Node, puis image minimale). Le frontend applique `apk upgrade`
et vérifie sa configuration avec `nginx -t` pendant le build.

### docker-compose.prod.yml

```bash
make env                                  # ou complétez .env à la main
# DEPLOYHUB_TAG=<sha d'un commit de main publié par la CI> dans .env
docker login ghcr.io                      # seulement si les paquets GHCR sont privés
make prod-up                              # http://127.0.0.1:8080
make prod-down
```

Pour tester sans GHCR : `make images`, puis `DEPLOYHUB_TAG=local make prod-up`.

- **PostgreSQL n'est pas exposé** : aucun port publié, et il est seul sur le réseau `db`, marqué `internal`
  (pas d'accès sortant). Ses données sont dans le volume `pgdata`.
- **L'API n'a pas de port publié** non plus : on la joint par le proxy `/api/` du frontend.
- Seul le frontend publie un port, sur `DEPLOYHUB_BIND:DEPLOYHUB_PORT` (`127.0.0.1:8080` par défaut).
- `restart: unless-stopped`, healthchecks et `depends_on: service_healthy` (PostgreSQL, puis API, puis frontend).
- API et frontend : système de fichiers en lecture seule (`/tmp` en tmpfs), `cap_drop: ALL`, `no-new-privileges`.
- Logs Docker limités à 5 fichiers de 10 Mo par service.
- Un seul DeployHub par hôte Docker : au démarrage, l'API supprime les conteneurs `io.deployhub.managed` qu'elle ne
  connaît pas. Ne lancez pas la stack de dev et celle de prod en même temps.

## CI/CD

`.github/workflows/ci.yml` :

| Déclencheur | Jobs |
| --- | --- |
| Pull request et push sur `main` | **backend** : `gofmt`, `go vet`, golangci-lint v2.16.0, `go test -race` ; **frontend** : `npm ci`, Prettier et vérification des types, Vitest, build de production |
| Push sur `main` seulement, si les deux jobs passent | **images** (api et frontend) : build, scan Trivy, push sur GHCR avec le SHA complet du commit comme tag |

- Permissions minimales : `contents: read` pour tout le workflow. Seul le job `images` a en plus `packages: write`.
- Toutes les actions sont épinglées par SHA de commit (version en commentaire), et `actions/checkout` ne garde pas
  le token (`persist-credentials: false`).
- Caches : modules Go (`actions/setup-go`), npm (`actions/setup-node`), couches Docker (`type=gha`).
- Trivy v0.77.0 fait échouer le job sur toute vulnérabilité `HIGH` ou `CRITICAL` qui a un correctif. Rien n'est
  publié dans ce cas.
- Aucun secret à créer pour la CI : la publication utilise le `GITHUB_TOKEN` fourni par GitHub.

`make lint` lance le même golangci-lint (via Docker) et le lint du frontend en local.

## Base de données

Les migrations sont dans `backend/internal/database/migrations/NNNN_nom.up.sql`. Elles sont embarquées dans le binaire
et appliquées au démarrage, chacune dans sa transaction, sous un verrou consultatif PostgreSQL.
Les versions appliquées sont listées dans `schema_migrations`.

Tables : `users`, `projects`, `deployments`, `deployment_logs`, `webhook_deliveries`. Deux index uniques partiels garantissent
au plus un déploiement actif (`queued` ou `building`) et au plus un `running` par projet.
Les workers prennent le plus ancien `queued` avec `FOR UPDATE SKIP LOCKED`.

## Sécurité

### Accès au socket Docker : à lire avant d'installer

Pour construire et lancer des conteneurs, l'API monte `/var/run/docker.sock`. **Quiconque contrôle ce socket est root sur l'hôte** :
il peut lancer un conteneur privilégié, monter `/` ou lire tous les autres conteneurs. Conséquences :

- Un compte DeployHub, ou un token JWT volé, équivaut à un accès root à la machine.
- Une faille dans l'API équivaut à un accès root.
- **Le `Dockerfile` d'un dépôt déployé s'exécute sur votre machine** : ses étapes `RUN` peuvent faire n'importe quoi
  dans la limite du build (réseau, CPU, mémoire). Ne déployez que des dépôts en qui vous avez confiance.
- Ne publiez jamais le port de l'API, ni le socket Docker, sur une interface publique. Utilisez un VPN ou un tunnel SSH.
- Pour réduire le risque : faites tourner DeployHub sur une machine ou une VM dédiée, Docker en mode rootless,
  ou un proxy du socket qui n'autorise que les appels nécessaires.

### Mesures en place

- Seules les URL `https://github.com/<owner>/<repo>` sont acceptées. Les noms de branche sont validés
  (pas de `-` au début, pas de `..`, pas de caractères spéciaux), à l'écriture et à nouveau avant chaque clone.
- Aucune commande shell : le clone utilise go-git, et le build comme les conteneurs passent par l'API Docker.
  Les sous-modules ne sont pas récupérés et les liens symboliques ne sont jamais suivis lors de la création du contexte.
- Conteneurs des apps : jamais privilégiés, toutes les capabilities retirées sauf `CHOWN`, `DAC_OVERRIDE`, `FOWNER`,
  `SETGID`, `SETUID` et `NET_BIND_SERVICE`, `no-new-privileges`, process `init`, limites de mémoire (sans swap),
  de CPU et de nombre de process, ports publiés seulement sur `127.0.0.1` par défaut.
- Les apps sont sur le réseau `deployhub-apps`, séparé de PostgreSQL.
- L'API tourne avec un utilisateur non root (image distroless), avec seulement le groupe du socket Docker.
- Mots de passe hachés avec bcrypt. Un login avec un e-mail inconnu prend le même temps qu'avec un mauvais mot de passe.
- JWT HS256 uniquement, avec émetteur et expiration obligatoires. `alg: none` et les autres algorithmes sont refusés.
- Corps JSON limités à 1 Mo, champs inconnus refusés. Les erreurs 500 ne renvoient aucun détail interne.
- La WebSocket vérifie l'origine (`ALLOWED_ORIGINS` pour en ajouter).
- Webhook : signature HMAC-SHA256 vérifiée en temps constant avant de lire le contenu, corps limité à 5 Mo,
  livraisons dédoublonnées, route désactivée (404) sans secret.
- L'API n'utilise pas `middleware.RealIP` de Chi, qui fait confiance aux en-têtes `X-Forwarded-For` envoyés par le client.
- Nginx : CSP stricte (`script-src 'self'`), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy`, pas de version
  affichée. Les logs d'accès n'enregistrent jamais la query string (la WebSocket y porte `access_token`), et les erreurs
  Nginx sous `/api/` ne sont pas journalisées pour la même raison.
- Images : utilisateurs non root, scannées par Trivy avant publication.

## Limites connues

- Les images construites ne sont jamais supprimées, pour permettre le rollback : nettoyez-les avec `docker image prune`
  ou `docker rmi deployhub/<projet>:<tag>`.
- Le build utilise le builder classique de Docker (pas BuildKit), donc pas de `RUN --mount`.
- Seuls les dépôts GitHub publics sont supportés (pas de token de clone).
- La sonde considère l'app prête dès qu'elle répond en HTTP avec un code inférieur à 500 sur `/`.
- Le port hôte est choisi par Docker : il change à chaque déploiement.
- Un seul secret de webhook pour tous les projets. Un push reçu pendant qu'un déploiement du même projet est en cours
  n'en crée pas un second : un déploiement `queued` clonera la dernière version, mais un déploiement `building` garde
  le commit qu'il a déjà cloné.
- `GET /projects` ne renvoie pas le dernier déploiement de chaque projet : le tableau de bord fait une requête
  `GET /projects/{id}/deployments` par projet. C'est suffisant pour quelques dizaines de projets. Un champ agrégé
  dans l'API éviterait ces appels, il n'a pas été ajouté.
