SERVICES := profile scooter rental pricing api-gateway
MODULES := $(addprefix services/,$(SERVICES)) scooterctl
K3S_VER := v1.35.2

.PHONY: all cli build up deploy stop status test vet generate generate-local proto-tools xo-tools generate-xo migrate
all: cli
cli:
	mkdir -p bin
	cd scooterctl && GOWORK=off go build -trimpath -o ../bin/scooterctl ./cmd/scooterctl
up: cli
	./bin/scooterctl up --timeout 15m
build: cli
	./bin/scooterctl build --timeout 15m
deploy: cli
	./bin/scooterctl deploy --timeout 10m
stop: cli
	./bin/scooterctl stop
status: cli
	./bin/scooterctl status
test:
	@set -e; for module in $(MODULES); do (cd "$$module" && GOWORK=off go test -race ./...); done
vet:
	@set -e; for module in $(MODULES); do (cd "$$module" && GOWORK=off go vet ./...); done
generate:
	@set -e; for service in $(SERVICES); do $(MAKE) -C services/$$service generate; done
generate-local:
	@set -e; for service in $(SERVICES); do $(MAKE) -C services/$$service generate-local; done
proto-tools:
	$(MAKE) -C services/api-gateway proto-tools
xo-tools:
	./tools/install-xo.sh
generate-xo:
	./tools/generate-xo.sh "$(SERVICE)"
migrate:
	@test -n "$(SERVICE)" || (echo 'Specify SERVICE and POSTGRES_DSN' >&2; exit 1)
	goose -dir "services/$(SERVICE)/tools/migrations" postgres "$$POSTGRES_DSN" up
	
.PHONY: clean-bin clean-images
clean-images:
	@for svc in $(SERVICES); do \
		for img in $$(docker images --format='{{.Repository}}:{{.Tag}}' scooterflow/$$svc); do \
			docker image rm $$img || true; \
		done; \
	done
clean-bin:
	-@rm -fr bin

.PHONY: sync
sync:
	go work sync
	set -e; for module in $(MODULES); do (cd "$$module" && go mod tidy); done

.PHONY: fetch-k3s-airgap clean-k3s-airgap build-k3s
fetch-k3s-airgap:
	@set -ex; \
	tmp=tmp/k3s-$(K3S_VER); \
	mkdir -p $$tmp; \
	test -f $$tmp/k3s-sha256sum-amd64.txt || \
	curl -s -L -o $$tmp/sha256sum-amd64.txt \
		"https://github.com/k3s-io/k3s/releases/download/$(K3S_VER)%2Bk3s1/sha256sum-amd64.txt"; \
	test -f tmp/k3s-airgap-images-amd64.tar.zst || \
	curl -s -L -o $$tmp/k3s-airgap-images-amd64.tar.zst \
		"https://github.com/k3s-io/k3s/releases/download/$(K3S_VER)%2Bk3s1/k3s-airgap-images-amd64.tar.zst"; \
	(cd $$tmp && sha256sum -c sha256sum-amd64.txt --ignore-missing)

clean-k3s-airgap:
	-rm -fr tmp/k3s-$(K3S_VER)

build-k3s: fetch-k3s-airgap
	docker image inspect local/k3s-airgap:$(K3S_VER)-k3s1 > /dev/null 2>&1 || \
	docker build --build-arg VER=$(K3S_VER) -t local/k3s-airgap:$(K3S_VER)-k3s1 .
