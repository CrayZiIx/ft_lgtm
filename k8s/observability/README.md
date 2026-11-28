# Local observability stack

Run `make deploy-observability` in the Linux k3s VM. It deploys one replica
each of Prometheus, Loki, Tempo, the OpenTelemetry Collector, and Grafana.
Prometheus, Loki, Tempo, and Grafana keep data on k3s `local-path` PVCs. The
Collector stores file offsets on a small PVC so a restart does not duplicate
or skip backend logs. These volumes live on this VM and need backup before
the VM is replaced.

```text
backend OTLP/HTTP -> Collector -> Tempo (traces)
                           \--> Prometheus scrape endpoint (metrics)
backend stdout ----> Collector filelog -> Loki (logs)
Tempo span metrics ---------------------> Prometheus
Grafana reads Prometheus, Tempo, and Loki
```

The Collector reads only the `lgtm-backend` container logs under
`/var/log/pods` on this single node. Its filelog receiver parses containerd
log framing and preserves the backend's JSON line with `trace_id`. Grafana's
Tempo data source searches Loki for that ID when you click **Logs for this
span**. The Prometheus data source links histogram exemplars to Tempo.

After deployment, add the VM IP to the client machine's `/etc/hosts` for
`grafana.lgtm.local`. Log in at `http://grafana.lgtm.local` as `admin` using:

```sh
kubectl -n lgtm get secret grafana-admin -o jsonpath='{.data.password}' | base64 -d
```

Confirm the five Pods are Ready with `kubectl -n lgtm get pods` and look at
their logs if a rollout fails. After a backend request, check that Prometheus
has `lgtm_executions_total`, Loki has a backend JSON log line with the same
`trace_id`, and Tempo has the four request spans. Open the two provisioned
LGTM dashboards; click a duration exemplar and then **Logs for this span**.

The configs and dashboard queries are prepared here, but need a live VM run
to verify image startup, data ingestion, and Grafana links. The local PVCs and
single replicas are deliberate for a one-VM school evaluation, not an HA
deployment.
