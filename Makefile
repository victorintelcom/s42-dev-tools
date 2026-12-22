BIN := pulsar-dev-tool
RUN := ./$(BIN)

.DEFAULT_GOAL := help
.PHONY: help tui build test clean up setup start down status config list \
	publish-company publish-driver publish-vehicle scenario verify

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'
	@echo
	@echo "Variables: COMPANY_ID, DRIVER_ID, VEHICLE_ID, STATUS (optional), AVRO_DIR (optional)"
	@echo "Example:   make publish-company COMPANY_ID=001xx STATUS=Inactive"

tui: build ## Open the interactive terminal UI
	$(RUN) tui

build: ## Build the pulsar-dev-tool binary
	go build -o $(BIN) .

test: ## Run Go tests
	go test ./...

clean: ## Remove the built binary
	rm -f $(BIN)

up: build ## Start the Pulsar container and wait until ready
	$(RUN) up

setup: build ## Create topics and subscriptions
	$(RUN) setup

start: up setup ## Start the broker and create topics

down: build ## Remove the Pulsar container
	$(RUN) down

status: build ## Show container and cluster status
	$(RUN) status

config: build ## Print the pulsar: yml snippet for application-dev.yml
	$(RUN) config

list: build ## List companies, drivers and vehicles from the local DB
	$(RUN) list

publish-company: build ## Publish a company (COMPANY_ID=, STATUS=)
	@test -n "$(COMPANY_ID)" || (echo "COMPANY_ID is required"; exit 2)
	$(RUN) publish-company --company-id $(COMPANY_ID) $(if $(STATUS),--status $(STATUS)) $(if $(AVRO_DIR),--avro-dir $(AVRO_DIR))

publish-driver: build ## Publish a driver (DRIVER_ID=, STATUS=)
	@test -n "$(DRIVER_ID)" || (echo "DRIVER_ID is required"; exit 2)
	$(RUN) publish-driver --driver-id $(DRIVER_ID) $(if $(STATUS),--status $(STATUS)) $(if $(AVRO_DIR),--avro-dir $(AVRO_DIR))

publish-vehicle: build ## Publish a vehicle (VEHICLE_ID=, STATUS=)
	@test -n "$(VEHICLE_ID)" || (echo "VEHICLE_ID is required"; exit 2)
	$(RUN) publish-vehicle --vehicle-id $(VEHICLE_ID) $(if $(STATUS),--status $(STATUS)) $(if $(AVRO_DIR),--avro-dir $(AVRO_DIR))

scenario: build ## Publish Inactive company then Active driver (COMPANY_ID=)
	@test -n "$(COMPANY_ID)" || (echo "COMPANY_ID is required"; exit 2)
	$(RUN) scenario --company-id $(COMPANY_ID)

verify: build ## Print resulting state for a company (COMPANY_ID=)
	@test -n "$(COMPANY_ID)" || (echo "COMPANY_ID is required"; exit 2)
	$(RUN) verify --company-id $(COMPANY_ID)
