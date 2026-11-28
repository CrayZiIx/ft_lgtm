IPFS_PATH ?= $(HOME)/.ipfs-lgtm-test
IPFS_GATEWAY_URL ?= http://127.0.0.1:8081
OTEL_EXPORTER_OTLP_ENDPOINT ?= http://127.0.0.1:4318
KUBECONFIG ?= $(HOME)/.kube/lgtm-k3s.yaml
export KUBECONFIG

.PHONY: start-backend
start-backend:
	@set -eu; \
	if [ "$$(uname -s)" != Linux ]; then echo "Backend execution requires Linux" >&2; exit 1; fi; \
	export PATH="$(HOME)/.cargo/bin:$(HOME)/.wasmtime/bin:$(HOME)/.local/bin:$$PATH"; \
	for tool in go rustc bwrap wasmtime ipfs curl; do \
		command -v "$$tool" >/dev/null || { echo "Missing tool: $$tool" >&2; exit 1; }; \
	done; \
	export IPFS_PATH="$(IPFS_PATH)"; \
	export IPFS_GATEWAY_URL="$(IPFS_GATEWAY_URL)"; \
	export OTEL_EXPORTER_OTLP_ENDPOINT="$(OTEL_EXPORTER_OTLP_ENDPOINT)"; \
	if curl -fsS --max-time 1 -X POST http://127.0.0.1:5001/api/v0/id >/dev/null 2>&1; then \
		echo "Kubo is already running on port 5001; stop it before using this target" >&2; exit 1; \
	fi; \
	if [ ! -f "$$IPFS_PATH/config" ]; then ipfs init --profile=server; fi; \
	ipfs config Addresses.Gateway /ip4/127.0.0.1/tcp/8081; \
	work_dir=$$(mktemp -d); \
	ipfs daemon --offline > "$$work_dir/ipfs.log" 2>&1 & ipfs_pid=$$!; \
	trap 'kill "$$ipfs_pid" 2>/dev/null || true; wait "$$ipfs_pid" 2>/dev/null || true; rm -rf "$$work_dir"' EXIT; \
	ready=0; \
	for attempt in 1 2 3 4 5 6 7 8 9 10; do \
		if curl -fsS --max-time 1 -X POST http://127.0.0.1:5001/api/v0/id >/dev/null 2>&1; then ready=1; break; fi; \
		if ! kill -0 "$$ipfs_pid" 2>/dev/null; then break; fi; \
		sleep 1; \
	done; \
	if [ "$$ready" -ne 1 ]; then cat "$$work_dir/ipfs.log" >&2; exit 1; fi; \
	(cd backend && go build -o "$$work_dir/lgtm-backend" ./cmd); \
	echo "Backend: http://127.0.0.1:8080 (Ctrl-C stops it and Kubo)"; \
	"$$work_dir/lgtm-backend"

# Run these targets inside a Debian/Ubuntu Linux VM. k3s owns its containerd;
# Docker builds the image and the tar import makes it available to k3s.
.PHONY: vm-install build-backend-image probe-backend deploy-ipfs deploy-observability deploy-backend deploy
vm-install:
	@test "$$(uname -s)" = Linux || { echo "Run this target in the Linux VM" >&2; exit 1; }
	@command -v apt-get >/dev/null || { echo "Debian/Ubuntu with apt-get is required" >&2; exit 1; }
	sudo apt-get update
	sudo apt-get install -y ca-certificates curl docker.io openssl
	sudo systemctl enable --now docker
	@set -eu; if ! command -v k3s >/dev/null; then \
		installer=$$(mktemp); trap 'rm -f "$$installer"' EXIT; \
		curl -fsSL https://get.k3s.io -o "$$installer"; \
		sudo sh "$$installer" server; \
	fi
	@install -d -m 0700 "$(HOME)/.kube"
	@sudo install -m 0600 -o "$$(id -u)" -g "$$(id -g)" /etc/rancher/k3s/k3s.yaml "$(KUBECONFIG)"
	@kubectl get nodes

build-backend-image:
	sudo docker build -f backend/Dockerfile -t lgtm-backend:dev .
	sudo docker save lgtm-backend:dev | sudo k3s ctr images import -

probe-backend: build-backend-image
	kubectl apply -f k8s/namespace.yaml
	kubectl -n lgtm delete job bubblewrap-probe --ignore-not-found
	kubectl apply -f k8s/probe/bubblewrap.yaml
	@kubectl -n lgtm wait --for=condition=complete job/bubblewrap-probe --timeout=180s || { kubectl -n lgtm logs job/bubblewrap-probe; exit 1; }
	kubectl -n lgtm logs job/bubblewrap-probe

deploy-ipfs:
	kubectl apply -f k8s/namespace.yaml
	kubectl apply -k k8s/ipfs
	kubectl -n lgtm rollout status statefulset/kubo --timeout=180s

deploy-observability:
	kubectl apply -f k8s/namespace.yaml
	@if ! kubectl -n lgtm get secret grafana-admin >/dev/null 2>&1; then \
		kubectl -n lgtm create secret generic grafana-admin --from-literal=password="$$(openssl rand -hex 18)"; \
	fi
	kubectl -n lgtm create configmap grafana-dashboards \
		--from-file=dashboards/executions.json --from-file=dashboards/traces.json \
		--dry-run=client -o yaml | kubectl apply -f -
	kubectl apply -k k8s/observability
	kubectl -n lgtm rollout restart deployment/prometheus deployment/loki deployment/tempo deployment/otel-collector deployment/grafana
	@for name in prometheus loki tempo otel-collector grafana; do \
		kubectl -n lgtm rollout status "deployment/$$name" --timeout=180s || exit 1; \
	done

# This target intentionally fails before applying the Deployment if the Pod
# cannot run Bubblewrap with the candidate restricted security profile.
deploy-backend: probe-backend
	kubectl apply -k k8s/backend
	kubectl -n lgtm rollout restart deployment/lgtm-backend
	kubectl -n lgtm rollout status deployment/lgtm-backend --timeout=180s

# The frontend has not been implemented yet; this deploys every available
# application and observability component on the single VM.
deploy: deploy-ipfs deploy-observability deploy-backend
