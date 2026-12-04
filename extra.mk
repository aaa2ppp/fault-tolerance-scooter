export GOTOOLCHAIN := go1.26.1
export K3S_IMAGES ?= $(PWD)/k3s-images
GOARCH ?= $(shell go env GOARCH)
K3S_VER := v1.35.2
TMP_DIR := ./tmp

.PHONY: clean-bin clean-images
clean-images:
	@for svc in $(SERVICES); do \
		for img in $$(docker images --format='{{.Repository}}:{{.Tag}}' scooterflow/$$svc); do \
			docker image rm $$img || true; \
		done; \
	done
clean-bin:
	-@rm -fr bin

.PHONY: work sync
work:
	rm -f go.work go.work.sum
	go work init
	go work use -r .
	# Clay requires the post-split root genproto module.
	go work edit -replace=google.golang.org/genproto=google.golang.org/genproto@v0.0.0-20251103181224-f26f9409b101

sync:
	@set -e; for module in $(MODULES); do (cd "$$module" && go mod tidy); done
	@go work sync
	@set -e; for module in $(MODULES); do (cd "$$module" && go mod tidy); done

$(K3S_IMAGES)/k3s-airgap-images-$(GOARCH).tar.zst:
	mkdir -p $(TMP_DIR)
	mkdir -p $(K3S_IMAGES)
	curl -s -L -o $(TMP_DIR)/sha256sum-$(GOARCH).txt \
		"https://github.com/k3s-io/k3s/releases/download/$(K3S_VER)%2Bk3s1/sha256sum-$(GOARCH).txt"
	curl -s -L -o $(TMP_DIR)/k3s-airgap-images-$(GOARCH).tar.zst \
		"https://github.com/k3s-io/k3s/releases/download/$(K3S_VER)%2Bk3s1/k3s-airgap-images-$(GOARCH).tar.zst"
	(cd $(TMP_DIR) && sha256sum -c sha256sum-$(GOARCH).txt --ignore-missing)
	mv -f $(TMP_DIR)/k3s-airgap-images-$(GOARCH).tar.zst $(K3S_IMAGES)/

.PHONY: fetch-k3s-airgap-images
fetch-k3s-airgap-images: $(K3S_IMAGES)/k3s-airgap-images-$(GOARCH).tar.zst

.PHONY: preload
preload: cli fetch-k3s-airgap-images
	docker inspect rancher/k3s:$(K3S_VER)-k3s1 >/dev/null 2>&1 || \
	docker pull rancher/k3s:$(K3S_VER)-k3s1
	TIMESTAMP=0 ./bin/scooterctl preload

