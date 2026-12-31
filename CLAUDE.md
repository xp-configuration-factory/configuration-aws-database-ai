# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

A Crossplane v2 configuration package, built as an Upbound project. Its API is one namespaced kind, `SQLInstance` (`aws.platform.upbound.io/v1alpha1`), which creates an Amazon RDS instance (PostgreSQL or MariaDB) in a network of `configuration-aws-network` and shows its CloudWatch metrics. A `CronOperation` in the same package lets an Anthropic Claude model change the instance class.

README.md is the user's documentation: prerequisites, behaviour, costs. Keep it in step with the code.

## Layout

- `apis/definition.yaml`: the XRD. Every field is described there.
- `apis/composition-rds-metrics.yaml`: the only composition. Steps: `sqlinstance` (the embedded function) → `fetch-metrics` (`function-rds-metrics`) → `crossplane-contrib-function-auto-ready`. There is no AI step in it.
- `apis/mrap.yaml`: the `ManagedResourceActivationPolicy`. A managed resource type that the function composes has to be listed here.
- `functions/sqlinstance/`: the embedded function, in Go.
- `operations/rds-intelligent-scaling-cron/operation.yaml`: the scaling, a `CronOperation` with `function-claude`. Installed with the package.
- `examples/`: manifests that work together in the namespace `database-team`. `rds-intelligent-scaling-watch/` is a `WatchOperation` that isn't installed with the package.
- `tests/test-sqlinstance/`: the composition tests, in Go. `tests/e2etest-sqlinstance/`: the end-to-end test, in Go.
- `upbound.yaml`: the dependencies and their versions, and the Crossplane version the package needs.
- `perf-scale-demo.sh`, `simple-demo-scaling-monitor.sh`: load test and monitor for the scaling, see the README.
- `v2-migration-guide.md`: how the package moved to Crossplane v2. Its code samples are not the present code.

## Development Commands

These need no control plane. The `up` commands need Docker:

```bash
# Build the package. Also generates the Go models in .up/, which the function and the tests import
up project build

# Render the composition
up composition render --xrd=apis/definition.yaml apis/composition-rds-metrics.yaml examples/mariadb-xr-rds-metrics.yaml --function-credentials=tests/test-credentials.yaml

# Run the composition tests
up test run tests/test-sqlinstance/

# Run the function's unit tests, after a build
(cd functions/sqlinstance && go test ./...)
```

These need a control plane:

```bash
# Run the end-to-end test on an Upbound control plane. It creates real resources in AWS, which cost money
up test run tests/e2etest-sqlinstance/ --e2e

# Install the project on a development control plane in kind, the operation included
up project run --local
```

## The Function (`functions/sqlinstance/`)

`fn.go` reads the request into an `input` (`input.go`, `params.go`), and `compose.go` runs the components on it. Each component builds one resource:

| File | Resource | Composition resource name (`names.go`) |
|---|---|---|
| `subnetgroup.go` | `SubnetGroup` | `compositeSQLInstanceDbSubnetGroup` |
| `instance.go` | `Instance` | `rds-instance` |
| `connectionsecret.go` | `Secret` | `connection-secret` |

Don't change these; users would lose data or access:

- **The composition resource names.** Another name deletes the resource and creates a new one: for `rds-instance`, an empty database in place of the old one, which has no final snapshot (`skipFinalSnapshot: true`).
- **The instance's `identifier`**, which is the `SQLInstance`'s name. The metrics are looked up by it too.
- **The connection Secret's name**, `<name>-connection`, **and its keys** `endpoint`, `host`, `port`, `username` and `password`. A key is left out until the observed instance has its value. The provider writes a Secret of its own, `<name>-rds-conn`, where the function gets the password from.

The network is found by the label `networks.aws.platform.upbound.io/network-id`, whose value is `networkRef.id`. The Secret in `passwordSecretRef` is read from the `SQLInstance`'s namespace; the field `namespace` in it is ignored.

## Metrics

`function-rds-metrics` writes `status.performanceMetrics`. Its region is fixed in the composition: `us-west-2`. It reads the Secret `aws-creds` in `crossplane-system`, not the `ProviderConfig`. Without that Secret the pipeline fails and nothing is composed; with credentials that AWS refuses, `metrics` is empty and the rest works. `tests/test-credentials.yaml` has such credentials, for rendering and tests.

## Scaling

What `operations/rds-intelligent-scaling-cron/operation.yaml` says:

- Every minute, for the `SQLInstance` with the label `scale: me` in the namespace `database-team`. `function-claude` takes exactly one: with none or several it fails, and nothing is scaled.
- Up above 60 % CPU, below 15 % free memory or above 85 % connections. Down below 20 % CPU with more than 60 % free memory and less than 30 % connections.
- Along `db.t3.micro`, `db.t3.small`, `db.t3.medium` and `db.t3.large`, with at least 5 minutes between two scalings.
- The model is `claude-haiku-4-5`, and the API key is in the Secret `claude` in `crossplane-system`, under `ANTHROPIC_API_KEY`.

Thresholds, cooldown and classes are text in the prompt: the model decides, and no code checks its answer. The answer is a patch that sets `spec.parameters.instanceClass` and these annotations:

- `intelligent-scaling/last-scaled-decision`: the reasoning, also when nothing changes
- `intelligent-scaling/last-scaled`: the time of the last scaling
- `intelligent-scaling/last-analyzed`: the time of the last analysis that changed nothing

`status.claudeDecision` is in the XRD, but nothing writes it.

Every run with the Secret in place and one matching `SQLInstance` is a call to a paid API. Schedule, model and prompt decide what users pay.

```bash
kubectl get sqlinstance rds-metrics-database-ai-mysql -n database-team -o jsonpath='{.metadata.annotations.intelligent-scaling/last-scaled-decision}'
kubectl get instance.rds.aws.m.upbound.io -n database-team -l crossplane.io/composite=rds-metrics-database-ai-mysql -o jsonpath='{.items[0].spec.forProvider.instanceClass}'
kubectl get cronoperation,operation
```

Operations are an alpha feature of Crossplane and need its argument `--enable-operations`, which Upbound Crossplane (UXP) v2 sets by default. From v2.2 on it is in the default value of the chart's `args`, so whoever sets `args` has to keep it there. Upstream Crossplane needs it added.

## Another Package with the Same API

`configuration-aws-database` defines the same XRD. The two packages can't be on one control plane, and an `SQLInstance` that moves from one to the other gets a new, empty database while the old one is deleted.
