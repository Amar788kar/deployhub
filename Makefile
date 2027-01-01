SHELL := /bin/bash
.DEFAULT_GOAL := help

-include .env
export

.PHONY: help env network up down logs ps test test-back test-front vet fmt build run psql reset front-install front-dev front-build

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
