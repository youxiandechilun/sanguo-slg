.PHONY: run-game run-admin test sync-configs sim-balance db-up

run-game:
	go run ./cmd/gameserver

run-admin:
	go run ./cmd/adminserver

test:
	go test -v ./...

sync-configs:
	python ./tools/sync_configs_to_unity.py

sim-balance:
	python ./tools/sim_battle_balance.py

db-up:
	docker compose -f ./deploy/docker-compose.yml up -d
