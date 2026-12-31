# AWS Database Configuration with AI-Driven Scaling

This repository contains an Upbound project, tailored for users establishing their initial control plane with [Upbound](https://cloud.upbound.io). It deploys Amazon RDS database instances (PostgreSQL or MariaDB), shows their CloudWatch metrics in the `SQLInstance`'s status, and can let an Anthropic Claude model change the size of a database.

## Overview

The core components of a custom API in [Upbound Project](https://docs.upbound.io/learn/control-plane-project/) include:

- **CompositeResourceDefinition (XRD):** Defines the API's structure.
- **Composition(s):** Configures the Functions Pipeline
- **Embedded Function(s):** Encapsulates the Composition logic and implementation within a self-contained, reusable unit

In this specific configuration, the API contains:

- **an [AWS Database](/apis/definition.yaml) custom resource type**, the namespaced `SQLInstance`.
- **Composition:** Configured in [/apis/composition-rds-metrics.yaml](/apis/composition-rds-metrics.yaml)
- **Embedded Function:** The Composition logic is encapsulated within an [embedded function](/functions/sqlinstance/) written in Go
- **Operation:** A [CronOperation](/operations/rds-intelligent-scaling-cron/operation.yaml) that scales a database

```
SQLInstance ──▶ composition
                  1. embedded function     ──▶ RDS instance, subnet group, connection Secret
                  2. function-rds-metrics  ──▶ status.performanceMetrics
                  3. function-auto-ready
                                                      │
                                                      ▼
                CronOperation, every minute: function-claude reads the SQLInstance
                                                      │
                                                      ▼
                spec.parameters.instanceClass and the annotations intelligent-scaling/*
```

## Not together with configuration-aws-database

[configuration-aws-database](https://marketplace.upbound.io/configurations/upbound/configuration-aws-database) is another package that defines the same API, `sqlinstances.aws.platform.upbound.io`.

- The two can't be installed on one control plane.
- Don't replace one with the other while an `SQLInstance` exists. They compose the database under different names, so the `SQLInstance` gets a new, empty database, and **the old one is deleted without a final snapshot**.

## Before the first SQLInstance

| What | Where | Needed for |
|---|---|---|
| Crossplane v2.0.3 or later | | the package |
| Secret `aws-creds`, key `credentials` | namespace `crossplane-system` | reading the metrics. **Without it the composition fails, and no database is created.** |
| `ProviderConfig` (`aws.m.upbound.io/v1beta1`) named `default`, or as in `providerConfigName` | the `SQLInstance`'s namespace | creating the AWS resources |
| `Network` (from [configuration-aws-network](https://marketplace.upbound.io/configurations/upbound/configuration-aws-network), which is installed as a dependency) | the `SQLInstance`'s namespace, and the same region | the subnets and the security group. `networkRef.id` is the `Network`'s `spec.parameters.id`. |
| The Secret in `passwordSecretRef` | the `SQLInstance`'s namespace | the master password. With `autoGeneratePassword: true` it is created for you. |
| Secret `claude`, key `ANTHROPIC_API_KEY` | namespace `crossplane-system` | scaling only |
| Operations enabled in Crossplane | | scaling only |

The Secret `aws-creds` in `crossplane-system` is separate from the `ProviderConfig`: the metrics are read with the first, the database is created with the second. `aws-creds` holds an AWS credentials file whose `[default]` section has `aws_access_key_id` and `aws_secret_access_key` (and `aws_session_token` for temporary credentials), for an identity that may call `cloudwatch:GetMetricStatistics`. When AWS refuses these credentials, the metrics stay empty and the rest works.

Operations are an alpha feature of Crossplane, switched on with the argument `--enable-operations`. Upbound Crossplane (UXP) v2 sets it by default. From v2.2 on it is part of the default value of the Helm chart's `args`, so if you set `args` yourself, keep it there. With upstream Crossplane, add it to the chart's `args`. Without it the `CronOperation` is installed and does nothing. To see the arguments that are set:

```bash
kubectl get deployment crossplane -n crossplane-system -o jsonpath='{.spec.template.spec.containers[0].args}'
```

## Quick start

These steps create the examples, a network and a MariaDB database in `us-west-2`, in the namespace `database-team`.

1. Install the package on a development control plane, here a local one in kind. For others, see [Deployment](#deployment).

   ```bash
   up project run --local
   ```

2. Create the namespace and the AWS credentials, once for the metrics and once for the `ProviderConfig`:

   ```bash
   kubectl apply -f examples/ns-database-team.yaml
   kubectl create secret generic aws-creds -n crossplane-system --from-file=credentials=$HOME/.aws/credentials
   kubectl create secret generic aws-creds -n database-team --from-file=credentials=$HOME/.aws/credentials
   kubectl apply -f examples/providerconfig-aws-static.yaml
   ```

   On an Upbound control plane, [examples/providerconfig-aws-oidc.yaml](/examples/providerconfig-aws-oidc.yaml) logs in without a key: put the ARN of your own role in it, and leave out the Secret in `database-team`. The Secret in `crossplane-system` is needed all the same.

3. Create the network and the database:

   ```bash
   kubectl apply -f examples/network-rds-metrics.yaml
   kubectl apply -f examples/mariadb-xr-rds-metrics.yaml
   kubectl get sqlinstance -n database-team --watch
   ```

   The MariaDB example is made for the load test below: it is `publiclyAccessible`, and the network's security group lets every address reach the database port. [examples/postgres-xr-rds-metrics.yaml](/examples/postgres-xr-rds-metrics.yaml) is not publicly accessible.

4. For scaling, add the API key. **From here on you pay Anthropic for a call every minute**, see [What it costs](#what-it-costs):

   ```bash
   kubectl create secret generic claude \
     --from-literal=ANTHROPIC_API_KEY=your-api-key \
     -n crossplane-system
   ```

## Using an SQLInstance

```yaml
apiVersion: aws.platform.upbound.io/v1alpha1
kind: SQLInstance
metadata:
  name: my-intelligent-db
  namespace: database-team  # the only namespace the operation scales in
  labels:
    scale: me               # on one SQLInstance only
spec:
  crossplane:
    compositionSelector:
      matchLabels:
        type: rds-metrics
  parameters:
    engine: mariadb
    engineVersion: "10.11"
    storageGB: 20
    region: us-west-2
    instanceClass: db.t3.micro
    networkRef:
      id: rds-metrics-database-ai-scale
    autoGeneratePassword: true
    passwordSecretRef:
      name: my-db-password
      key: password
```

All fields are described in [/apis/definition.yaml](/apis/definition.yaml). The network is the one from the quick start. The MariaDB example has the label `scale: me` too: where both exist, remove it from one of them, or neither is scaled.

**The name is the database's identifier in AWS.** It has to follow the RDS rules for identifiers, and it works once per AWS account and region: a second `SQLInstance` of that name, in another namespace or on another control plane, doesn't get a database of its own.

**Deleting an `SQLInstance` deletes the database, without a final snapshot.** To keep the database in AWS, set `managementPolicies` to `["Create", "Observe", "Update", "LateInitialize"]` before you delete the `SQLInstance`.

### Connecting to the database

The connection details are in the Secret `<SQLInstance name>-connection`, in the `SQLInstance`'s namespace:

| Key | Value |
|---|---|
| `endpoint` | `host:port` |
| `host` | Hostname |
| `port` | Port |
| `username` | Master username, `masteruser` |
| `password` | Master password |

The Secret exists from the start, but a key is missing until its value is known. It is complete once the `SQLInstance` is Ready. The database in the instance is named `upbound`.

```bash
kubectl get secret my-intelligent-db-connection -n database-team -o jsonpath='{.data.password}' | base64 -d
```

### Metrics

`function-rds-metrics` writes the CloudWatch metrics to the `SQLInstance`:

```yaml
status:
  performanceMetrics:
    databaseName: my-intelligent-db
    region: us-west-2
    timestamp: "2026-01-15T10:20:56Z"
    metrics:
      CPUUtilization:
        value: 1.98
        unit: Percent
        timestamp: "2026-01-15T10:15:00Z"
      # DatabaseConnections, FreeableMemory, FreeStorageSpace, ReadIOPS, WriteIOPS
```

They are read in `us-west-2` only, which is set in the composition. A database in another region works, but has no metrics, and nothing to be scaled by.

```bash
kubectl get sqlinstance my-intelligent-db -n database-team -o jsonpath='{.status.performanceMetrics}' | jq .
```

## Scaling

The scaling is experimental: its thresholds are chosen for a demonstration, and the decision is a language model's. Everything about it is in [/operations/rds-intelligent-scaling-cron/operation.yaml](/operations/rds-intelligent-scaling-cron/operation.yaml), which is installed with the package.

- **When:** every minute (`* * * * *`).
- **What:** the one `SQLInstance` with the label `scale: me` in the namespace `database-team`. With none, or with more than one, the operation fails without asking the model, and nothing is scaled. It also fails every minute while the Secret `claude` is missing. The databases themselves aren't affected.
- **Up:** CPU above 60 %, free memory below 15 %, or connections above 85 %.
- **Down:** CPU below 20 %, free memory above 60 % and connections below 30 %, all of them for a sustained period.
- **Between:** `db.t3.micro`, `db.t3.small`, `db.t3.medium` and `db.t3.large`.
- **How often:** at least 5 minutes between two scalings.

These are instructions in the prompt, which the model follows by its own judgement; no code enforces them. It gets only the latest value of each metric, and free memory in bytes and connections as a number, so the percentages of those two are its estimate.

The operation changes `spec.parameters.instanceClass`. RDS applies the change immediately, not in a maintenance window, and the database is unavailable while it restarts on the new class. If you apply your manifest again with the old `instanceClass`, you set the class back.

### Reading the decision

The model's reasoning is in annotations of the `SQLInstance`:

| Annotation | Value |
|---|---|
| `intelligent-scaling/last-scaled-decision` | The reasoning of the last decision, also when nothing was changed |
| `intelligent-scaling/last-scaled` | The time of the last scaling |
| `intelligent-scaling/last-analyzed` | The time of the last analysis that changed nothing |

```yaml
metadata:
  annotations:
    intelligent-scaling/last-analyzed: "2026-01-15T10:21:04Z"
    intelligent-scaling/last-scaled-decision: "CPU utilization at 1.98% is well below the 60% threshold, already on db.t3.micro..."
```

```bash
# The last decision
kubectl get sqlinstance my-intelligent-db -n database-team -o jsonpath='{.metadata.annotations.intelligent-scaling/last-scaled-decision}'

# The operation, and its latest runs
kubectl get cronoperation rds-intelligent-scaling-cron
kubectl get operations
```

Each decision replaces the one before. `status.claudeDecision` is part of the API, but nothing writes it.

### What it costs

Once the Secret `claude` exists and one `SQLInstance` matches, the operation calls Anthropic's paid API every minute, 1,440 times a day, whether or not there is anything to scale. What that costs depends on:

- the **schedule**: every 10 minutes is a tenth of the calls;
- the **model**, `claude-haiku-4-5`, and Anthropic's price for it;
- the **tokens per call**: the prompt contains the whole `SQLInstance`, and the answer includes the reasoning.

AWS charges for the database, more for a larger class, and for CloudWatch requests according to its own prices.

To pay less, change `schedule` in `operations/rds-intelligent-scaling-cron/operation.yaml` and deploy your own build of the project. A schedule changed with `kubectl` doesn't last: the `CronOperation` belongs to the package, and Crossplane sets it back. To stop the calls, delete the Secret `claude` or remove the label `scale: me`.

### Scaling on every change instead

[examples/rds-intelligent-scaling-watch/operation.yaml](/examples/rds-intelligent-scaling-watch/operation.yaml) is a `WatchOperation` for the same purpose. It isn't installed with the package. It differs from the `CronOperation`:

- It runs whenever any `SQLInstance` changes, in every namespace and with or without the label. New metrics in the status are a change too, and each run is a call to the paid API.
- It only scales up: CPU above 85 %, free memory below 15 %, or connections above 85 %.
- It names no model, so `function-claude` uses its default.

## Load test

Two scripts show the scaling at work, by default with the MariaDB example, `rds-metrics-database-ai-mysql` in `database-team`. Both use the current kubectl context.

`perf-scale-demo.sh` puts load on the database. It needs `kubectl` and `mysqlslap`, and a MariaDB database that your machine can reach. The database can start on any class, but the operation scales up to `db.t3.large` at most:

```bash
# The MariaDB example
./perf-scale-demo.sh

# Another SQLInstance and namespace
./perf-scale-demo.sh my-intelligent-db database-team
```

- It reads the connection details from the connection Secret and the instance class from the RDS `Instance`. When it can't read one of them, it stops before it puts any load on the database.
- It starts `mysqlslap` with 50 concurrent clients that run `BENCHMARK` queries.
- Every 20 seconds it prints the CPU utilization, the instance class and the last decision.
- It stops as soon as the class differs from the one at the start, up or down, or after 5 minutes. A class that can't be read in between is shown as `unknown` and doesn't count as a scaling. The metrics cover 5 minutes, so the scaling can come later than that: run it again.
- At the end it stops every `mysqlslap` process on your machine.

`simple-demo-scaling-monitor.sh` prints the CPU utilization, free memory, connections, instance class and all `intelligent-scaling/*` annotations until you press Ctrl+C. It needs `kubectl` and `yq`:

```bash
# The MariaDB example, every 45 seconds
./simple-demo-scaling-monitor.sh

# Another SQLInstance and namespace, every 30 seconds
./simple-demo-scaling-monitor.sh my-intelligent-db database-team 30
```

When the load ends and the CPU utilization stays below 20 %, the operation can scale the database down again.

## Testing

The configuration can be tested using the following commands. All need Docker; only the end-to-end tests need a control plane.

- `up project build` to build the package
- `up composition render --xrd=apis/definition.yaml apis/composition-rds-metrics.yaml examples/mariadb-xr-rds-metrics.yaml --function-credentials=tests/test-credentials.yaml` to render the composition. The credentials are the example key from AWS's documentation, so the metrics are empty.
- `up test run tests/test-sqlinstance/` to run composition tests
- `up test run tests/e2etest-sqlinstance/ --e2e` to run end-to-end tests. They create a network and two databases in AWS and delete them again, on an Upbound control plane that logs in with the role in [/tests/e2etest-sqlinstance/](/tests/e2etest-sqlinstance/): put your own there. They don't test metrics or scaling.

## Deployment

- Execute `up project run`, which includes the operation. With `--local` it creates a local control plane in kind. On Upbound Cloud it pushes the package first: add `--repository` with a repository that you can push to.
- Alternatively, install the Configuration from the [Upbound Marketplace](https://marketplace.upbound.io/configurations/upbound/configuration-aws-database-ai)
- Check [examples](/examples/) for example XR(Composite Resource)

The versions of the dependencies are in [/upbound.yaml](/upbound.yaml).

## Next steps

This repository serves as a foundational step. To enhance the configuration, consider:

1. create new API definitions in this same repo
2. editing the existing API definition to your needs

To learn more about how to build APIs for your managed control planes in Upbound, read the guide on [Upbound's docs](https://docs.upbound.io/).
