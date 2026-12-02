# Requirements

From the case brief. Status is updated by the PR that delivers the item.

## Deliverables and constraints
| ID | Requirement | Met by | Status |
|---|---|---|---|
| C1 | Any language and tooling | Go, kubebuilder | done |
| C2 | Architecture diagram | `docs/design.md` | open |
| C3 | Design document, max 3 pages (diagram included) | `docs/design.md` | open |
| C4 | Working prototype of one part | Rollout controller | open |
| C5 | Prototype logs to STDOUT | JSON logs, checked by the end-to-end test | done |
| C6 | Prototype exposes metrics | `/metrics`, checked by the end-to-end test; custom metrics to come | partly |
| C7 | Workflow to test, build and deploy (dry-run) | `.github/workflows/ci.yml` | done |
| C8 | Branching strategy | `CONTRIBUTING.md` | done |
| C9 | Code and git history for discussion | Squash commits + PRs | ongoing |
| C10 | Clear how it works in practice without real infrastructure | Simulator-to-production mapping in the design | open |
| C13 | Assumptions stated | `docs/assumptions.md` | done |

## What the solution must cover
| ID | Area | Points | Status |
|---|---|---|---|
| R1 | Cluster lifecycle | create; upgrade Kubernetes version, node images, add-ons; decommission; consistent on-prem and cloud | open |
| R2 | Workload delivery | application, policy, shared add-on; progressive rollout; rollback; unreachable clusters | open |
| R3 | Configuration and drift | desired state defined, stored, reconciled; drift detected | open |
| R4 | Hybrid connectivity and identity | clusters, networks, secrets, workload identity across the boundary | open |
| R5 | Capacity and placement | placement on-prem and cloud; burst; failover | open |
| R6 | App-team experience | teams do not choose cluster, region or provider | open |

## Scenario
| ID | Element | Status |
|---|---|---|
| S1 | 300 clusters: 120 on-prem in 6 data centers (bare metal), 180 cloud in 3 regions | open |
| S2 | Critical CVE: control plane and node upgrade within 14 days | open |
| S3 | Bad add-on release stopped before it reaches more than a small share | open |
| S4 | 10% of on-prem clusters (12) temporarily unreachable | open |

## Focus areas
| ID | Area | Status |
|---|---|---|
| F1 | Resiliency and blast radius control | open |
| F2 | Scalability of the management plane | open |
| F3 | Observability and fleet-wide visibility | open |
| F4 | Security and consistency across environments | open |
| F5 | Operability and day-2 operations | open |
