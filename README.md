<div align="center">

# DeployHub

**Mini-plateforme de déploiement auto-hébergée**

Elle clone un dépôt GitHub, construit son image Docker, lance le conteneur et affiche les logs en direct.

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
| 4 | Webhook GitHub, Dockerfiles de prod, CI/CD GitHub Actions | à venir |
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
│       ├── config/             variables d'environnement
│       └── httpx/              erreurs JSON uniformes, logs slog
├── frontend/                   application Angular 22 (standalone, signals, TypeScript strict)
│   ├── src/app/core/           client API, auth JWT (guard, interceptor), flux WebSocket, validateurs
│   ├── src/app/pages/          connexion, tableau de bord, formulaire, projet, déploiement
│   ├── src/app/shared/         badge de statut, états vide/chargement/erreur, dialogue, icônes
│   ├── proxy.conf.json         proxy de dev /api -> 127.0.0.1:8080 (WebSocket incluse)
│   └── DESIGN.md               direction visuelle, tokens, règles
├── deploy/                     fichiers de production (jour 4)
├── docs/screenshots/           captures de l'interface
├── docker-compose.yml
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

En production, l'interface (`make front-build`, fichiers statiques dans `frontend/dist/frontend/browser`) doit être
servie par un reverse proxy qui transmet `/api/` à l'API en retirant le préfixe, WebSocket comprises, sur la même origine.
Sinon, ajoutez l'origine de l'interface à `ALLOWED_ORIGINS`. Les fichiers de production arrivent au jour 4.

## Configuration

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `DATABASE_URL` | (requis) | URL PostgreSQL. Compose la construit à partir des variables `POSTGRES_*` |
| `JWT_SECRET` | (requis) | Secret HS256, 32 caractères minimum |
| `JWT_TTL` | `12h` | Durée de validité d'un token |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | (vides) | Compte admin créé ou mis à jour au démarrage. Mot de passe de 12 caractères minimum |
| `HTTP_ADDR` | `:8080` | Adresse d'écoute |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error` |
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

Toutes les routes sauf `/healthz` et `/auth/login` demandent `Authorization: Bearer <token>`.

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

## Base de données

Les migrations sont dans `backend/internal/database/migrations/NNNN_nom.up.sql`. Elles sont embarquées dans le binaire
et appliquées au démarrage, chacune dans sa transaction, sous un verrou consultatif PostgreSQL.
Les versions appliquées sont listées dans `schema_migrations`.

Tables : `users`, `projects`, `deployments`, `deployment_logs`. Deux index uniques partiels garantissent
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

## Limites connues

- Les images construites ne sont jamais supprimées, pour permettre le rollback : nettoyez-les avec `docker image prune`
  ou `docker rmi deployhub/<projet>:<tag>`.
- Le build utilise le builder classique de Docker (pas BuildKit), donc pas de `RUN --mount`.
- Seuls les dépôts GitHub publics sont supportés (pas de token de clone).
- La sonde considère l'app prête dès qu'elle répond en HTTP avec un code inférieur à 500 sur `/`.
- Le port hôte est choisi par Docker : il change à chaque déploiement.
- `GET /projects` ne renvoie pas le dernier déploiement de chaque projet : le tableau de bord fait une requête
  `GET /projects/{id}/deployments` par projet. C'est suffisant pour quelques dizaines de projets. Un champ agrégé
  dans l'API éviterait ces appels, il n'a pas été ajouté.
