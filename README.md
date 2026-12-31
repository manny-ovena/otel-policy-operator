# otel-policy-operator

A Kubernetes operator that sends an application's metrics and logs to Grafana when you add a label to it.

> **Status: design stage.** The policy API is defined, but the controller is still a scaffold. Unless a section says otherwise, the behavior described here is planned and does not work yet. See [Milestones](#milestones) for the order of work.

## Description

A platform team applies one cluster-scoped `OpenTelemetryPolicy`. The policy provides the observability stack, installing whatever the cluster does not already have, and holds the settings for collecting telemetry. App teams then opt in by labeling their workloads. They do not need to edit code, install agents or have access to the policy.

```text
             metrics
labeled app ─────────► OpenTelemetry Collector ─────► Prometheus ─────► Grafana
     │                        ▲          │                                 ▲
     └────────────────────────┘          └──────────► Loki ────────────────┘
               logs                         logs
```

Prometheus stores only metrics, so Loki is included to store logs.

## Planned usage

**1. The platform team applies a policy.** Every setting has a default, so a minimal policy is enough:

```yaml
apiVersion: observability.invariantsolutions.ai/v1alpha1
kind: OpenTelemetryPolicy
metadata:
  name: standard
spec:
  instrumentation:
    defaultApplicationType: aspnetcore
```

**2. An app team labels a Deployment**, in any namespace, with the name of the policy:

```yaml
metadata:
  labels:
    observability.invariantsolutions.ai/policy: standard
    # Optional: overrides the policy's default application type
    observability.invariantsolutions.ai/application-type: java
```

**3. The operator connects the app.** It annotates the Deployment's pod template so that the OpenTelemetry Operator injects the right agent. **This restarts the app's pods.** Removing the label reverses the change, which restarts them again.

**4. The app's metrics and logs appear in Grafana**, on a dashboard for its application type. The policy's `status.grafanaURL` shows where to find it.

## Infrastructure

The stack has five components, set up in this order:

| Component | Purpose |
| --- | --- |
| cert-manager | Issues the certificates that the OpenTelemetry Operator's webhooks need |
| OpenTelemetry Operator | Runs the collectors and injects agents into apps |
| Prometheus, with the Prometheus Operator | Stores metrics |
| Loki | Stores logs |
| Grafana | Displays metrics and logs |

### Existing components are reused

Before installing a component, the operator checks whether the cluster already has it.

- **Not found:** the operator installs it from the upstream Helm chart, at a pinned version.
- **Found:** installation is skipped. The operator does not upgrade, reconfigure or take ownership of it.
- **Found more than once, or not reachable:** the operator does not guess. It reports the problem in the policy's status and waits for you to set `endpoint`.
- **Outside the cluster:** set `mode: Existing` and `endpoint`, and nothing is installed.

Installed components are marked with the policy that created them, so only that policy manages their settings and upgrades. Any other policy treats them as existing.

An existing component must be able to accept the data:

- **Prometheus** needs its remote-write receiver enabled, or `writeMode: Scrape` with the Prometheus Operator.
- **Loki** must accept OTLP logs.
- **Grafana** needs credentials in `authSecretRef`. The operator only adds data sources and dashboards.

If a requirement is not met, the policy reports it and leaves the component unchanged.

### Infrastructure is never removed

Other workloads may come to depend on the stack, so the operator never uninstalls any of the five components, including ones it installed. Deleting a policy:

- **Removes** what belongs only to that policy: its collectors, and the annotations on its labeled apps, which restarts them.
- **Keeps** cert-manager, the OpenTelemetry Operator, Prometheus, Loki and Grafana, with their stored data, data sources and dashboards.

To remove a component, uninstall it yourself once you know that nothing else uses it.

## Policy properties

All properties are under `spec`. No property is required in every policy; a few are required in the situations noted in the tables. Secrets are read from `infrastructure.namespace`.

### `infrastructure`

`<component>` is one of `certManager`, `openTelemetryOperator`, `prometheus`, `loki` or `grafana`.

| Property | Go type | Default | Required | Validation | Description |
| --- | --- | --- | --- | --- | --- |
| `namespace` | `string` | `observability` | No | Same rule as a Kubernetes `Namespace` name (RFC 1123 label): lowercase letters, digits and `-`, starting and ending with a letter or digit, up to 63 characters | Where components and collectors are installed |
| `<component>.mode` | `InstallMode` | `Auto` | No | `Auto` or `Existing` | `Auto` reuses the component if found and installs it if not. `Existing` never installs it |
| `<component>.version` | `string` | Pinned per operator release | No | Full [SemVer 2](https://semver.org/) version, optionally prefixed with `v`, such as `1.2.3` or `v1.2.3-rc.1`. Ranges such as `^1.2.0` are not accepted | Exact Helm chart version to install |
| `<component>.values` | `*apiextensionsv1.JSON` | None | No | YAML object | Extra Helm values for the installation |
| `prometheus.endpoint`, `loki.endpoint`, `grafana.endpoint` | `string` | Discovered | Conditional: if the component is outside the cluster or cannot be discovered | `http://` or `https://` URL | Address of an existing component |
| `prometheus.authSecretRef`, `loki.authSecretRef`, `grafana.authSecretRef` | `*SecretReference` | None | Conditional: if the existing component needs credentials. Always for an existing Grafana | `name` is required and must be a valid Secret name | Credentials for an existing component |
| `prometheus.writeMode` | `PrometheusWriteMode` | `RemoteWrite` | No | `RemoteWrite` or `Scrape` | `RemoteWrite` sends metrics to Prometheus. `Scrape` has Prometheus collect them through a ServiceMonitor |
| `prometheus.retention`, `loki.retention` | `string` | `15d` | No | Whole number of days, weeks or years, such as `15d`, `2w` or `1y` | How long data is kept |
| `prometheus.storageSize`, `loki.storageSize` | `*resource.Quantity` | `20Gi` | No | Kubernetes quantity greater than 0, such as `20Gi` | Persistent volume size |
| `prometheus.storageClassName`, `loki.storageClassName` | `string` | Cluster default | No | Valid StorageClass name | Storage class for the volume |
| `grafana.adminSecretRef` | `*SecretReference` | Generated | No | `name` is required and must be a valid Secret name | Administrator credentials |
| `grafana.ingress` | `*Ingress` | Disabled | No | `host` is required. `className` and `tlsSecretName` are optional. All must be valid DNS names | Exposes Grafana outside the cluster on `host`. Omitting `className` uses the default IngressClass, and omitting `tlsSecretName` leaves TLS off |

`version`, `values`, `retention`, the storage settings, `adminSecretRef` and `ingress` apply only to components this policy installs.

### Telemetry

| Property | Go type | Default | Required | Validation | Description |
| --- | --- | --- | --- | --- | --- |
| `instrumentation.defaultApplicationType` | `ApplicationType` | None | Conditional: unless every labeled app sets its own | `aspnetcore`, `dotnet`, `java`, `nodejs`, `python` or `sdk` | [Application type](#application-types) for labeled apps that do not set their own. Takes one value: `aspnetcore` already includes everything in `dotnet` |
| `instrumentation.env` | `[]corev1.EnvVar` | None | No | List of Kubernetes environment variables with unique names | Extra environment variables for the injected agent |
| `collector.replicas` | `*int32` | `1` | No | Integer, at least 1 | Number of collector replicas |
| `collector.resources` | `*corev1.ResourceRequirements` | Set by the operator | No | Kubernetes resource requirements. Requests cannot exceed limits | CPU and memory requests and limits |
| `metrics.enabled` | `*bool` | `true` | No | Boolean | Collects metrics |
| `metrics.interval` | `string` | `60s` | No | Whole number of seconds, minutes or hours, such as `60s` or `5m` | How often apps export metrics |
| `metrics.useStandardMetrics` | `*bool` | `true` | No | Boolean | Keeps only the standard metrics for the application type, plus `include`. When `false`, keeps everything the agent emits |
| `metrics.include` | `[]string` | None | No | List of unique, non-empty names | Extra metric names to keep |
| `metrics.exclude` | `[]string` | None | No | List of unique, non-empty names | Metric names to drop. Takes priority over `include` |
| `metrics.resourceAttributes` | `map[string]string` | None | No | Map of strings with non-empty keys, up to 64 entries | Extra labels for every metric, such as team or environment |
| `logs.enabled` | `*bool` | `true` | No | Boolean | Collects logs |
| `logs.source` | `LogSource` | `Stdout` | No | `Stdout` or `OTLP` | `Stdout` reads container output through a collector on each node and works for any language. `OTLP` uses logs exported by the agent or SDK |
| `logs.minSeverity` | `LogSeverity` | None | No | `Trace`, `Debug`, `Info`, `Warn`, `Error` or `Fatal` | Drops logs below this [OpenTelemetry severity](https://opentelemetry.io/docs/specs/otel/logs/data-model/#field-severitynumber). Logs with no recognizable level are kept |
| `dashboards.enabled` | `*bool` | `true` | No | Boolean | Creates Grafana dashboards |
| `dashboards.folder` | `string` | `OpenTelemetry` | No | Non-empty string | Grafana folder for the dashboards |

### Status

| Property | Description |
| --- | --- |
| `conditions` | One condition per component, plus an overall `Ready` |
| `infrastructure` | Whether each component was installed or reused, and its address |
| `matchedWorkloads` | Number of workloads using the policy |
| `grafanaURL` | Address of Grafana |

### Full example

This policy reuses an existing Prometheus and customizes the rest:

```yaml
apiVersion: observability.invariantsolutions.ai/v1alpha1
kind: OpenTelemetryPolicy
metadata:
  name: production
spec:
  infrastructure:
    namespace: observability
    prometheus:
      mode: Existing
      endpoint: https://prometheus.example.com
      authSecretRef:
        name: prometheus-credentials
    loki:
      retention: 30d
      storageSize: 100Gi
    grafana:
      adminSecretRef:
        name: grafana-admin
  instrumentation:
    defaultApplicationType: aspnetcore
  collector:
    replicas: 2
  metrics:
    interval: 30s
    include:
      - orders.processed
    exclude:
      - kestrel.queued_requests
    resourceAttributes:
      environment: production
  logs:
    minSeverity: Warn
  dashboards:
    folder: Production
```

## Application types

The application type selects the agent, the standard metrics and the Grafana dashboard. Every dashboard also has a logs panel.

Each app has one type. `aspnetcore` is a superset of `dotnet`: it uses the same .NET agent, and its metrics and dashboard include everything in `dotnet`, so an ASP.NET Core app needs only `aspnetcore`.

| Type | Standard metrics |
| --- | --- |
| `aspnetcore` | `http.server.request.duration`, `http.server.active_requests`, `kestrel.active_connections`, `kestrel.connection.duration`, `kestrel.queued_requests`, `kestrel.rejected_connections`, `aspnetcore.diagnostics.exceptions`, plus everything in `dotnet` |
| `dotnet` | `dotnet.process.cpu.time`, `dotnet.process.memory.working_set`, `dotnet.gc.collections`, `dotnet.gc.pause.time`, `dotnet.gc.last_collection.heap.size`, `dotnet.thread_pool.thread.count`, `dotnet.thread_pool.queue.length`, `dotnet.exceptions`, `http.client.request.duration` |
| `java` | `jvm.memory.used`, `jvm.memory.limit`, `jvm.gc.duration`, `jvm.thread.count`, `jvm.cpu.recent_utilization`, `http.server.request.duration` |
| `nodejs` | `nodejs.eventloop.delay.p99`, `nodejs.eventloop.utilization`, `v8js.gc.duration`, `v8js.memory.heap.used`, `http.server.request.duration` |
| `python` | `process.cpu.utilization`, `process.memory.usage`, `cpython.gc.collections`, `http.server.request.duration` |
| `sdk` | For apps that already use an OpenTelemetry SDK. Only the export settings are injected, and all metrics are kept |

Names follow the [OpenTelemetry semantic conventions](https://opentelemetry.io/docs/specs/semconv/). Two things affect what you see:

- **Prometheus may show different names**, for example `http_server_request_duration_seconds`.
- **Older runtimes and agents may use older names.** For example, the `dotnet.*` runtime metrics are built into .NET 9 and later, while .NET 8 apps report `process.runtime.dotnet.*`. The operator will map each supported version to the same dashboard.

## Milestones

- [ ] **1. Policy API.** Make the policy cluster-scoped, and add its fields, validation, defaults and sample. *Done when invalid policies are rejected.*
- [ ] **2. Infrastructure.** Detect and reuse existing components, and install missing ones. *Done when an empty Kind cluster reaches `Ready`, a cluster with an existing Prometheus keeps it unchanged, and deleting the policy removes no component.*
- [ ] **3. ASP.NET Core metrics, end to end.** Label, agent injection, standard metrics and dashboard. *Done when labeling a sample app fills its dashboard, and removing the label restores the app.*
- [ ] **4. Logs.** Collect logs into Loki. *Done when the sample app's logs appear beside its metrics.*
- [ ] **5. More application types.** `dotnet`, `java`, `nodejs`, `python` and `sdk`. *Done when each has a tested sample and dashboard.*
- [ ] **6. Production readiness.** Upgrades, authentication, TLS, and support for StatefulSets and DaemonSets. *Done when an upgrade keeps stored data.*
- [ ] **7. Release.** End-to-end tests, published Helm chart and upgrade notes. *Done when a clean install works from the published chart.*

### Not planned

- Distributed tracing
- Sending telemetry between clusters
- Backing up Prometheus or Loki data

## Security

Installing this stack requires creating CRDs, cluster roles and webhooks, so the operator will need permissions close to cluster-admin. Policies are cluster-scoped so that only people with a cluster-level role can trigger installations. Limit who can create or edit them.

## Getting Started

These steps build and deploy the current scaffold, which does not yet act on policies.

### Prerequisites
- go version v1.26.0+
- docker version 17.03+.
- kubectl version v1.11.3+.
- Access to a Kubernetes v1.11.3+ cluster.

### To Deploy on the cluster
**Build and push your image to the location specified by `IMG`:**

```sh
make docker-build docker-push IMG=<some-registry>/otel-policy-operator:tag
```

**NOTE:** This image ought to be published in the personal registry you specified.
And it is required to have access to pull the image from the working environment.
Make sure you have the proper permission to the registry if the above commands don’t work.

**Install the CRDs into the cluster:**

```sh
make install
```

**Deploy the Manager to the cluster with the image specified by `IMG`:**

```sh
make deploy IMG=<some-registry>/otel-policy-operator:tag
```

> **NOTE**: If you encounter RBAC errors, you may need to grant yourself cluster-admin
privileges or be logged in as admin.

**Create instances of your solution**
You can apply the samples (examples) from the config/sample:

```sh
kubectl apply -k config/samples/
```

>**NOTE**: Ensure that the samples has default values to test it out.

### To Uninstall
**Delete the instances (CRs) from the cluster:**

```sh
kubectl delete -k config/samples/
```

**Delete the APIs(CRDs) from the cluster:**

```sh
make uninstall
```

**UnDeploy the controller from the cluster:**

```sh
make undeploy
```

## Project Distribution

Following the options to release and provide this solution to the users.

### By providing a bundle with all YAML files

1. Build the installer for the image built and published in the registry:

```sh
make build-installer IMG=<some-registry>/otel-policy-operator:tag
```

**NOTE:** The makefile target mentioned above generates an 'install.yaml'
file in the dist directory. This file contains all the resources built
with Kustomize, which are necessary to install this project without its
dependencies.

2. Using the installer

Users can just run 'kubectl apply -f <URL for YAML BUNDLE>' to install
the project, i.e.:

```sh
kubectl apply -f https://raw.githubusercontent.com/<org>/otel-policy-operator/<tag or branch>/dist/install.yaml
```

### By providing a Helm Chart

The operator's chart is kept in this repository so that it stays in step with the CRDs and permissions. It installs only the operator. The observability stack is installed later, when a policy is applied.

**Planned:** each release will publish the chart to GitHub Container Registry with the same version as the operator image:

```sh
helm install otel-policy-operator oci://ghcr.io/<org>/charts/otel-policy-operator \
  --version <version> --namespace otel-policy-operator-system --create-namespace
```

**To generate the chart yourself:**

1. Build the chart using the optional helm plugin

```sh
kubebuilder edit --plugins=helm/v2-alpha
```

2. See that a chart was generated under 'dist/chart', and users
can obtain this solution from there.

**NOTE:** If you change the project, you need to update the Helm Chart
using the same command above to sync the latest changes. Furthermore,
if you create webhooks, you need to use the above command with
the '--force' flag and manually ensure that any custom configuration
previously added to 'dist/chart/values.yaml' or 'dist/chart/manager/manager.yaml'
is manually re-applied afterwards.

## Contributing
// TODO(user): Add detailed information on how you would like others to contribute to this project

**NOTE:** Run `make help` for more information on all potential `make` targets

More information can be found via the [Kubebuilder Documentation](https://book.kubebuilder.io/introduction.html)

## License

Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

