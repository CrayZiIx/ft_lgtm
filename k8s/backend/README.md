# Backend deployment gate

`make deploy-backend` builds the Go/Rust/Wasmtime image, imports it into k3s,
runs the Bubblewrap Job, and **only after it passes** applies the Deployment.
The Job and Deployment use the same user ID, read-only root filesystem,
`RuntimeDefault` seccomp, dropped capabilities, and writable `/tmp` emptyDir.
This is a candidate profile. It becomes the selected backend profile only when
the Job passes on the evaluation VM.

The backend is a single-replica Deployment because each request's compiler
workspace is disposable. Its Service gives the Pod a stable in-cluster name.
Traefik sends `lgtm.local/api/...` to the Service. The frontend is not yet in
this branch; when it exists, give it the `/` route on `lgtm.local`.

Run in the Linux VM, after `make vm-install`:

```sh
make deploy-ipfs
make deploy-observability
make deploy-backend
kubectl -n lgtm get pods
curl -i -H 'Host: lgtm.local' http://127.0.0.1/healthz
curl -sS -H 'Host: lgtm.local' -H 'Content-Type: application/json' \
  -d '{"code":"fn main() { println!(\"Hello from LGTM\"); }"}' \
  http://127.0.0.1/api/v1/execute
```

The probe log must end in `PASS`. The API response should have `output`, a
directory CID, a gateway URL, and a trace ID. Use the CID with
`http://ipfs.lgtm.local/ipfs/<cid>/source.rs` and `output.txt`; add both local
hostnames to `/etc/hosts` if testing from outside the VM. Check the matching
trace, metric exemplar, and JSON log in Grafana.

If the Job fails, collect its log and the VM kernel and k3s versions before
changing the candidate profile. Do not deploy a backend that falls back to
unsandboxed `rustc`. The image uses `imagePullPolicy: Never`; its locally
imported `dev` tag is for this one-VM workflow, and the deploy target restarts
the Pod to pick up a rebuilt image.
