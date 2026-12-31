/*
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
*/

package controller

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"

	observabilityv1alpha1 "github.com/manny-ovena/otel-policy-operator/api/v1alpha1"
)

// createPolicy creates a policy from the YAML of its spec. Unknown fields are rejected.
func createPolicy(spec string) (*observabilityv1alpha1.OpenTelemetryPolicy, error) {
	content := map[string]any{}
	Expect(yaml.Unmarshal([]byte(spec), &content)).To(Succeed())

	obj := &unstructured.Unstructured{Object: map[string]any{"spec": content}}
	obj.SetGroupVersionKind(observabilityv1alpha1.SchemeGroupVersion.WithKind("OpenTelemetryPolicy"))
	obj.SetGenerateName("api-test-")
	if err := client.WithFieldValidation(k8sClient, "Strict").Create(ctx, obj); err != nil {
		return nil, err
	}
	DeferCleanup(func() {
		Expect(k8sClient.Delete(ctx, obj)).To(Succeed())
	})

	policy := &observabilityv1alpha1.OpenTelemetryPolicy{}
	Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), policy)).To(Succeed())
	return policy, nil
}

var _ = Describe("OpenTelemetryPolicy API", func() {
	It("should apply every default to an empty spec", func() {
		policy, err := createPolicy(`{}`)
		Expect(err).NotTo(HaveOccurred())
		spec := policy.Spec

		infra := spec.Infrastructure
		Expect(infra.Namespace).To(Equal("observability"))
		for _, component := range []observabilityv1alpha1.Component{
			infra.CertManager, infra.OpenTelemetryOperator,
			infra.Prometheus.Component, infra.Loki.Component, infra.Grafana.Component,
		} {
			Expect(component.Mode).To(Equal(observabilityv1alpha1.InstallModeAuto))
			Expect(component.Version).To(BeEmpty())
			Expect(component.Values).To(BeNil())
		}
		Expect(infra.Prometheus.WriteMode).To(Equal(observabilityv1alpha1.PrometheusWriteModeRemoteWrite))
		for _, storage := range []observabilityv1alpha1.Storage{infra.Prometheus.Storage, infra.Loki.Storage} {
			Expect(storage.Retention).To(Equal("15d"))
			Expect(storage.StorageSize.String()).To(Equal("20Gi"))
			Expect(storage.StorageClassName).To(BeEmpty())
		}
		Expect(infra.Grafana.Ingress).To(BeNil())

		Expect(spec.Instrumentation.DefaultApplicationType).To(BeEmpty())
		Expect(spec.Collector.Replicas).To(HaveValue(BeEquivalentTo(1)))
		Expect(spec.Collector.Resources).To(BeNil())
		Expect(spec.Metrics.Enabled).To(HaveValue(BeTrue()))
		Expect(spec.Metrics.Interval).To(Equal("60s"))
		Expect(spec.Metrics.UseStandardMetrics).To(HaveValue(BeTrue()))
		Expect(spec.Logs.Enabled).To(HaveValue(BeTrue()))
		Expect(spec.Logs.Source).To(Equal(observabilityv1alpha1.LogSourceStdout))
		Expect(spec.Logs.MinSeverity).To(BeEmpty())
		Expect(spec.Dashboards.Enabled).To(HaveValue(BeTrue()))
		Expect(spec.Dashboards.Folder).To(Equal("OpenTelemetry"))
	})

	It("should keep an explicit false", func() {
		policy, err := createPolicy(`
metrics: {enabled: false, useStandardMetrics: false}
logs: {enabled: false}
dashboards: {enabled: false}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(policy.Spec.Metrics.Enabled).To(HaveValue(BeFalse()))
		Expect(policy.Spec.Metrics.UseStandardMetrics).To(HaveValue(BeFalse()))
		Expect(policy.Spec.Logs.Enabled).To(HaveValue(BeFalse()))
		Expect(policy.Spec.Dashboards.Enabled).To(HaveValue(BeFalse()))
	})

	It("should keep nested Helm values", func() {
		policy, err := createPolicy(`infrastructure: {loki: {values: {a: {b: [1, true, x]}}}}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(policy.Spec.Infrastructure.Loki.Values.Raw).To(MatchJSON(`{"a":{"b":[1,true,"x"]}}`))
	})

	DescribeTable("should accept", func(spec string) {
		_, err := createPolicy(spec)
		Expect(err).NotTo(HaveOccurred())
	},
		Entry("the full example in the README", `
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
  folder: Production`),
		Entry("an existing Grafana with credentials",
			`infrastructure: {grafana: {mode: Existing, authSecretRef: {name: grafana}}}`),
		Entry("a Grafana ingress",
			`infrastructure: {grafana: {ingress: {host: grafana.example.com, className: nginx, tlsSecretName: tls}}}`),
		Entry("a chart version with a v prefix", `infrastructure: {certManager: {version: v1.2.3-rc.1}}`),
		Entry("a chart version with a pre-release and build metadata",
			`infrastructure: {certManager: {version: 1.2.3-alpha.1+ef365}}`),
		Entry("a namespace of 63 characters", `infrastructure: {namespace: `+strings.Repeat("a", 63)+`}`),
		Entry("agent variables and collector resources", `
instrumentation: {env: [{name: A, value: "1"}, {name: B, value: "2"}]}
collector: {resources: {requests: {cpu: 100m}, limits: {memory: 1Gi}}}`),
	)

	DescribeTable("should reject", func(spec, field string) {
		_, err := createPolicy(spec)
		Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got error: %v", err)
		Expect(err).To(MatchError(ContainSubstring(field)))
	},
		Entry("an invalid namespace", `infrastructure: {namespace: Not_Valid}`, "infrastructure.namespace"),
		Entry("a namespace of 64 characters",
			`infrastructure: {namespace: `+strings.Repeat("a", 64)+`}`, "infrastructure.namespace"),
		Entry("a namespace ending in a dash", `infrastructure: {namespace: team-}`, "infrastructure.namespace"),
		Entry("a namespace with a dot", `infrastructure: {namespace: team.a}`, "infrastructure.namespace"),
		Entry("an unknown mode", `infrastructure: {loki: {mode: Never}}`, "loki.mode"),
		Entry("an incomplete version", `infrastructure: {loki: {version: "1.2"}}`, "loki.version"),
		Entry("a version range", `infrastructure: {loki: {version: ^1.2.0}}`, "loki.version"),
		Entry("an empty pre-release identifier", `infrastructure: {loki: {version: 1.2.3-a..b}}`, "loki.version"),
		Entry("a pre-release number with a leading zero", `infrastructure: {loki: {version: 1.2.3-01}}`, "loki.version"),
		Entry("an empty build identifier", `infrastructure: {loki: {version: 1.2.3+a..b}}`, "loki.version"),
		Entry("values that are not an object", `infrastructure: {loki: {values: text}}`, "loki.values"),
		Entry("an endpoint without a scheme",
			`infrastructure: {loki: {endpoint: loki.example.com}}`, "loki.endpoint"),
		Entry("a Secret reference without a name", `infrastructure: {loki: {authSecretRef: {}}}`, "authSecretRef.name"),
		Entry("an invalid Secret name",
			`infrastructure: {grafana: {adminSecretRef: {name: Not_Valid}}}`, "adminSecretRef.name"),
		Entry("an existing Grafana without credentials",
			`infrastructure: {grafana: {mode: Existing}}`, "authSecretRef is required"),
		Entry("an ingress without a host", `infrastructure: {grafana: {ingress: {className: nginx}}}`, "ingress.host"),
		Entry("an unknown write mode", `infrastructure: {prometheus: {writeMode: Push}}`, "prometheus.writeMode"),
		Entry("a retention below a day", `infrastructure: {loki: {retention: 12h}}`, "loki.retention"),
		Entry("a zero retention", `infrastructure: {loki: {retention: 0d}}`, "loki.retention"),
		Entry("a zero storage size", `infrastructure: {loki: {storageSize: "0"}}`, "must be greater than 0"),
		Entry("a negative storage size", `infrastructure: {loki: {storageSize: -1}}`, "must be greater than 0"),
		Entry("an invalid storage class name",
			`infrastructure: {loki: {storageClassName: Not_Valid}}`, "loki.storageClassName"),
		Entry("an unknown application type",
			`instrumentation: {defaultApplicationType: cobol}`, "instrumentation.defaultApplicationType"),
		Entry("duplicate variables", `instrumentation: {env: [{name: A}, {name: A}]}`, "instrumentation.env"),
		Entry("zero replicas", `collector: {replicas: 0}`, "collector.replicas"),
		Entry("a zero interval", `metrics: {interval: 0s}`, "metrics.interval"),
		Entry("an interval below a second", `metrics: {interval: 500ms}`, "metrics.interval"),
		Entry("duplicate included metrics", `metrics: {include: [a, a]}`, "metrics.include"),
		Entry("an empty excluded metric", `metrics: {exclude: [""]}`, "metrics.exclude"),
		Entry("an empty attribute key", `metrics: {resourceAttributes: {"": x}}`, "keys must not be empty"),
		Entry("an unknown log source", `logs: {source: File}`, "logs.source"),
		Entry("a severity that is not from OpenTelemetry", `logs: {minSeverity: Warning}`, "logs.minSeverity"),
		Entry("an empty folder", `dashboards: {folder: ""}`, "dashboards.folder"),
	)
})
