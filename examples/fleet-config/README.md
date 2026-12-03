# Example: the fleet configuration repository

What the Git repository that drives the fleet looks like ([ADR 0003](../../docs/adr/0003-delivery-rollout-drift.md)). It is an example: nothing here is applied to a real cluster. In a real setup this is its own repository, separate from the controller.

```
clusters/<site>/<cluster>.yaml   one short file per cluster, written by a person in a pull request
profiles/                        what a cluster gets for the labels it has
rollouts/                        one Rollout per change: the gate for the fleet
services/                        one file per service, written by the application team
rendered/                        what the platform generates from a cluster file (not written by hand)
```

Each cell's Argo CD pulls `clusters/<its own site>/`, `profiles/` and `rollouts/`.

| File | Written by | Read by |
|---|---|---|
| `clusters/dc1/dc1-prod-07.yaml` | a person, when the cluster is added | the platform, which renders it |
| `rendered/dc1-prod-07/cluster.yaml` | generated | Cluster API in the dc1 cell, which builds the cluster |
| `rendered/dc1-prod-07/fleetcluster.yaml` | generated | the rollout controller in the dc1 cell |
| `services/bid-ranker.yaml` | the application team | the platform, which places and deploys the service |
| `rollouts/kubernetes-1.37.2.yaml` | a person; the freeze job sets `frozen` | the rollout controller in every cell |

The `Rollout` and `FleetCluster` files are checked against this repository's types by `api/v1alpha1/examples_test.go`. The Cluster API file shows the shape; its API versions must be pinned to the Cluster API release in use.
