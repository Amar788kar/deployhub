SHELL := /bin/bash
.DEFAULT_GOAL := help

-include .env
export

.PHONY: help env up down logs ps test vet fmt build run psql reset

help: ## Liste les commandes
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

env: ## Cree .env avec des secrets aleatoires
	@./scripts/gen-env.sh

up: ## Demarre PostgreSQL et l'API
	docker compose up -d --build

down: ## Arrete les conteneurs (garde les donnees)
	docker compose down

logs: ## Suit les logs de l'API
	docker compose logs -f api

ps: ## Etat des conteneurs
	docker compose ps

test: ## Tests unitaires avec le detecteur de races
	cd backend && go test -race -count=1 ./...

vet: ## Analyse statique
	cd backend && go vet ./...

fmt: ## Formate le code
	cd backend && gofmt -w .

build: ## Compile le binaire dans backend/bin/api
	cd backend && CGO_ENABLED=0 go build -o bin/api ./cmd/api

run: build ## Lance l'API hors Docker (PostgreSQL via docker compose)
	DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:5432/$(POSTGRES_DB)?sslmode=disable" ./backend/bin/api

psql: ## Ouvre psql dans le conteneur
	docker compose exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

reset: ## Arrete les conteneurs ET efface la base
	docker compose down -v
