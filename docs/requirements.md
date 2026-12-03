# Requirements

From the case brief. "Designed" means decided and recorded in an ADR; "built" means working code in this repository. Only the rollout controller is built; the case asks for a prototype of one part.

## Deliverables and constraints
| ID | Requirement | Met by | Status |
|---|---|---|---|
| C1 | Any language and tooling | Go, kubebuilder | done |
| C2 | Architecture diagram | [docs/design.md](design.md) | done |
| C3 | Design document, max 3 pages (diagram included) | [docs/design.md](design.md), [PDF](design.pdf) | done |
| C4 | Working prototype of one part | Rollout controller ([ADR 0009](adr/0009-prototype-scope.md)); `make demo` | done |
| C5 | Prototype logs to STDOUT | JSON logs, checked by the end-to-end test | done |
| C6 | Prototype exposes metrics | `/metrics`, checked by the end-to-end test; five rollout metrics | done |
| C7 | Workflow to test, build and deploy (dry-run) | `.github/workflows/ci.yml`: lint, test, build, deploy dry-run, end-to-end | done |
| C8 | Branching strategy | `CONTRIBUTING.md` | done |
| C9 | Code and git history for discussion | One squash commit per pull request | done |
| C10 | Clear how it works in practice without real infrastructure | "Built and simulated" in [ADR 0009](adr/0009-prototype-scope.md); [examples/fleet-config](../examples/fleet-config) | done |
| C13 | Assumptions stated | `docs/assumptions.md` | done |

## What the solution must cover
| ID | Area | Points | Status |
|---|---|---|---|
| R1 | Cluster lifecycle | create; upgrade Kubernetes version, node images, add-ons; decommission; consistent on-prem and cloud | designed: [ADR 0001](adr/0001-cluster-lifecycle.md), [ADR 0002](adr/0002-management-plane.md) |
| R2 | Workload delivery | application, policy, shared add-on; progressive rollout; rollback; unreachable clusters | designed: [ADR 0003](adr/0003-delivery-rollout-drift.md); rollout rules built |
| R3 | Configuration and drift | desired state defined, stored, reconciled; drift detected | designed: [ADR 0003](adr/0003-delivery-rollout-drift.md) |
| R4 | Hybrid connectivity and identity | clusters, networks, secrets, workload identity across the boundary | designed: [ADR 0004](adr/0004-connectivity-identity-secrets.md) |
| R5 | Capacity and placement | placement on-prem and cloud; burst; failover | designed: [ADR 0005](adr/0005-placement-burst-failover.md) |
| R6 | App-team experience | teams do not choose cluster, region or provider | designed: [ADR 0006](adr/0006-team-interface.md) |

## Scenario
| ID | Element | Status |
|---|---|---|
| S1 | 300 clusters: 120 on-prem in 6 data centers (bare metal), 180 cloud in 3 regions | designed: [ADR 0002](adr/0002-management-plane.md); simulated in the demo |
| S2 | Critical CVE: control plane and node upgrade within 14 days | designed: [ADR 0007](adr/0007-scenario.md); shown by the demo |
| S3 | Bad add-on release stopped before it reaches more than a small share | designed: [ADR 0007](adr/0007-scenario.md); shown by the demo |
| S4 | 10% of on-prem clusters (12) temporarily unreachable | designed: [ADR 0007](adr/0007-scenario.md); shown by the demo |

## Focus areas
| ID | Area | Status |
|---|---|---|
| F1 | Resiliency and blast radius control | designed: [ADR 0002](adr/0002-management-plane.md), [ADR 0003](adr/0003-delivery-rollout-drift.md) |
| F2 | Scalability of the management plane | designed: [ADR 0002](adr/0002-management-plane.md) |
| F3 | Observability and fleet-wide visibility | designed: [ADR 0008](adr/0008-fleet-visibility-operations.md); rollout metrics built |
| F4 | Security and consistency across environments | designed: [ADR 0003](adr/0003-delivery-rollout-drift.md), [ADR 0004](adr/0004-connectivity-identity-secrets.md) |
| F5 | Operability and day-2 operations | designed: [ADR 0001](adr/0001-cluster-lifecycle.md), [ADR 0008](adr/0008-fleet-visibility-operations.md) |
