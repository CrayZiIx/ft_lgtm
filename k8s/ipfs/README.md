# Kubo on one k3s VM

`kubo` is a one-replica StatefulSet. Its PVC holds `/data/ipfs`, including the
node key and pinned blocks, on k3s's `local-path` storage class. The PVC stays
on this VM: back it up before replacing the VM. The Service exposes Kubo's
administrative RPC only inside the cluster. Traefik routes
`http://ipfs.lgtm.local/ipfs/<cid>/` to the read-only gateway port, not RPC.

Kubo's swarm listens on VM port 4001/TCP and 4001/UDP so peers can fetch
blocks. Public gateway retrieval of a newly pinned CID also needs the VM and
router to allow inbound peer traffic, or another reachable peer to pin the CID.
This deployment cannot promise global reachability behind NAT.

After `make vm-install` and `make deploy-ipfs` on the Linux VM:

```sh
kubectl -n lgtm rollout status statefulset/kubo
kubectl -n lgtm get pvc
kubectl -n lgtm exec kubo-0 -- ipfs id
kubectl -n lgtm exec kubo-0 -- ipfs swarm peers
```

Add the VM IP to the host machine's `/etc/hosts` for `ipfs.lgtm.local`.
The Kubo RPC API on port 5001 must never be forwarded or exposed through
Ingress. The backend will use `http://kubo:5001` inside the cluster.
