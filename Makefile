SHELL := /bin/bash
GOLANGCI_VERSION := v2.16.0
.DEFAULT_GOAL := help

-include .env
export

.PHONY: help env network up down logs ps test test-back test-front lint vet fmt build run psql reset front-install front-dev front-build images prod-up prod-down webhook-test

help: ## Liste les commandes
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

env: ## Cree .env avec des secrets aleatoires
	@./scripts/gen-env.sh

network: ## Cree le reseau Docker des applications deployees
	@docker network inspect deployhub-apps >/dev/null 2>&1 || docker network create --label io.deployhub.managed=true deployhub-apps

up: network ## Demarre PostgreSQL et l'API
	docker compose up -d --build

down: ## Arrete les conteneurs (garde les donnees)
	docker compose down

logs: ## Suit les logs de l'API
	docker compose logs -f api

ps: ## Etat des conteneurs
	docker compose ps

test: test-back test-front ## Tous les tests (backend et frontend)

test-back: ## Tests Go avec le detecteur de races
	cd backend && go test -race -count=1 ./...

test-front: ## Tests Angular (Vitest)
	cd frontend && npx ng test --watch=false

lint: ## Lint Go (golangci-lint, version de la CI, via Docker) et frontend (Prettier, types)
	docker run --rm -v "$(CURDIR)/backend":/src -w /src golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint run ./...
	cd frontend && npm run lint

vet: ## Analyse statique
	cd backend && go vet ./...

fmt: ## Formate le code
	cd backend && gofmt -w .

build: ## Compile le binaire dans backend/bin/api
	cd backend && CGO_ENABLED=0 go build -o bin/api ./cmd/api

run: build ## Lance l'API hors Docker (PostgreSQL via docker compose)
	PROBE_VIA_NETWORK=false DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:5432/$(POSTGRES_DB)?sslmode=disable" ./backend/bin/api

psql: ## Ouvre psql dans le conteneur
	docker compose exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

reset: ## Arrete les conteneurs ET efface la base (les apps deployees restent)
	docker compose down -v

front-install: ## Installe les dependances du frontend
	cd frontend && npm ci

front-dev: ## Serveur de dev Angular sur http://127.0.0.1:4200 (proxy vers l'API)
	cd frontend && npx ng serve --host 127.0.0.1 --port 4200

front-build: ## Build de production dans frontend/dist/frontend/browser
	cd frontend && npx ng build

images: ## Construit les images de production en local (tag local)
	docker build -t ghcr.io/amar788kar/deployhub-api:local backend
	docker build -t ghcr.io/amar788kar/deployhub-frontend:local frontend

prod-up: network ## Stack de production (DEPLOYHUB_TAG=<sha> ou local)
	docker compose -f docker-compose.prod.yml up -d --no-build

prod-down: ## Arrete la stack de production (garde les donnees)
	docker compose -f docker-compose.prod.yml down

webhook-test: ## Envoie un push signe a l'API locale (voir scripts/webhook-test.sh -h)
	./scripts/webhook-test.sh
