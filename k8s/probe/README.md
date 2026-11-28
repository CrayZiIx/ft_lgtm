# Bubblewrap Pod gate

Run this on the **Linux k3s VM** before deploying the backend. The Job uses the
same image and the candidate restricted Pod profile. It must prove that nested
namespaces work, Rust compiles to WASM, Wasmtime runs it, and `include_str!`
cannot read a private file outside Bubblewrap's `/work` mount.

```sh
docker build -f backend/Dockerfile -t lgtm-backend:dev .
docker save lgtm-backend:dev | sudo k3s ctr images import -
kubectl create namespace lgtm --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -f k8s/probe/bubblewrap.yaml
kubectl wait -n lgtm --for=condition=complete job/bubblewrap-probe --timeout=120s
kubectl logs -n lgtm job/bubblewrap-probe
```

The last line must say `PASS: Bubblewrap compiled WASM and hid a private file`.
If the Job fails, read `kubectl logs -n lgtm job/bubblewrap-probe` and
`kubectl describe -n lgtm job/bubblewrap-probe`. Record the kernel, k3s version,
and exact error before changing a security setting. Never switch the backend to
an unsandboxed Rust compilation path. Delete the Job before rerunning it:
`kubectl delete -n lgtm job bubblewrap-probe`.

This probe is a gate, not evidence that the settings work on a different VM.
