# One-VM k3s layout

The subject calls for all services inside one Linux VM, local Kubernetes,
`lgtm.local`, `grafana.lgtm.local`, and `ipfs.lgtm.local`. This branch has the
backend but no frontend yet. The current `lgtm.local` route serves `/api` and
`/healthz`; a future frontend Deployment and `/` Ingress route will complete
the web playground.

## Kubernetes pieces

- **Pod:** the running container and its Linux isolation. The backend Pod has
  an ephemeral `/tmp` volume for each compilation job; the Pod can be replaced.
- **Deployment:** keeps one backend, Collector, Grafana, Loki, Tempo, and
  Prometheus Pod running. Their Services stay stable when Pods change.
- **StatefulSet:** keeps one Kubo Pod with a stable identity and volume. Kubo's
  pinned blocks and peer identity must survive a Pod restart.
- **Service:** a stable cluster DNS name and port, such as `kubo:5001` for the
  backend. A ClusterIP Service is reachable inside Kubernetes, not by browser.
- **Ingress:** Traefik chooses a Service by HTTP hostname and path. It serves
  the three required local hostnames on the VM's port 80.
- **PVC:** asks k3s `local-path` for disk that survives Pod replacement. The
  data remains on this VM; it is not a backup and does not survive VM loss.

The browser reaches Traefik, then the backend API, Grafana, or the Kubo
gateway. The backend reaches Kubo RPC privately and sends OTLP/HTTP to the
Collector. The Collector sends traces to Tempo, logs to Loki, and exposes
metrics for Prometheus. Grafana reads those three stores.

## Deployment order on Debian or Ubuntu VM

Give the VM enough CPU, memory, and disk for Rust plus the five telemetry
services. Start with at least 4 vCPUs, 8 GiB RAM, and 30 GiB free disk; raise
them if Pods are OOMKilled or PVCs fill. On the VM:

```sh
make vm-install
make deploy
kubectl -n lgtm get pods,pvc,ingress
```

`vm-install` keeps the admin kubeconfig at `~/.kube/lgtm-k3s.yaml` with mode
0600 and exports that path for all Make targets. To run `kubectl` directly in
a fresh shell, set `KUBECONFIG=$HOME/.kube/lgtm-k3s.yaml` first.

`make deploy` installs Kubo and the telemetry stack, then builds the backend
image and runs the Bubblewrap Job. **It applies the backend Deployment only
after that Job passes.** The Job's profile is a candidate until it has passed
on the actual VM. If it fails, inspect its log and VM kernel/k3s versions
before changing the profile; never fall back to running untrusted Rust without
Bubblewrap. `make probe-backend` can rerun the gate alone.

Map the VM IP to all three names in the client machine's `/etc/hosts`. Use
the gateway over HTTP for this local school setup. If the VM has NAT, forward
port 80 for browser access and 4001/TCP plus 4001/UDP for IPFS peers. Public
IPFS gateways need peer connectivity to fetch your CID; the local gateway
alone cannot prove that requirement.

Inspect the component-specific READMEs under `probe/`, `backend/`, `ipfs/`,
and `observability/` for checks. The root README and backend tutorial are
being edited separately and are not changed by these manifests.
