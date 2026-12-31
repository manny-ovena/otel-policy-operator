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

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// OpenTelemetryPolicySpec defines the desired state of OpenTelemetryPolicy
type OpenTelemetryPolicySpec struct {
	// infrastructure configures the observability stack.
	// +optional
	// +kubebuilder:default={}
	Infrastructure Infrastructure `json:"infrastructure,omitzero"`

	// instrumentation configures the agents injected into labeled apps.
	// +optional
	// +kubebuilder:default={}
	Instrumentation Instrumentation `json:"instrumentation,omitzero"`

	// collector configures the OpenTelemetry Collector.
	// +optional
	// +kubebuilder:default={}
	Collector Collector `json:"collector,omitzero"`

	// metrics configures metric collection.
	// +optional
	// +kubebuilder:default={}
	Metrics Metrics `json:"metrics,omitzero"`

	// logs configures log collection.
	// +optional
	// +kubebuilder:default={}
	Logs Logs `json:"logs,omitzero"`

	// dashboards configures the Grafana dashboards.
	// +optional
	// +kubebuilder:default={}
	Dashboards Dashboards `json:"dashboards,omitzero"`
}

// Infrastructure configures the components of the observability stack.
type Infrastructure struct {
	// namespace is where components and collectors are installed. Secrets are read from it.
	// +optional
	// +kubebuilder:default=observability
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Namespace string `json:"namespace,omitempty"`

	// certManager issues the certificates that the OpenTelemetry Operator's webhooks need.
	// +optional
	// +kubebuilder:default={}
	CertManager Component `json:"certManager,omitzero"`

	// openTelemetryOperator runs the collectors and injects agents into apps.
	// +optional
	// +kubebuilder:default={}
	OpenTelemetryOperator Component `json:"openTelemetryOperator,omitzero"`

	// prometheus stores metrics.
	// +optional
	// +kubebuilder:default={}
	Prometheus Prometheus `json:"prometheus,omitzero"`

	// loki stores logs.
	// +optional
	// +kubebuilder:default={}
	Loki Loki `json:"loki,omitzero"`

	// grafana displays metrics and logs.
	// +optional
	// +kubebuilder:default={}
	Grafana Grafana `json:"grafana,omitzero"`
}

// InstallMode controls whether the operator may install a component.
// +kubebuilder:validation:Enum=Auto;Existing
type InstallMode string

const (
	// InstallModeAuto reuses the component if found and installs it if not.
	InstallModeAuto InstallMode = "Auto"
	// InstallModeExisting never installs the component.
	InstallModeExisting InstallMode = "Existing"
)

// Component holds the settings shared by every component.
type Component struct {
	// mode is Auto to reuse the component if found and install it if not, or Existing to never install it.
	// +optional
	// +kubebuilder:default=Auto
	Mode InstallMode `json:"mode,omitempty"`

	// version is the exact Helm chart version to install: a full SemVer 2 version, optionally prefixed with v.
	// Defaults to the version pinned by the operator release.
	// +optional
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*)(\.(0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*))*)?(\+[0-9a-zA-Z-]+(\.[0-9a-zA-Z-]+)*)?$`
	Version string `json:"version,omitempty"`

	// values are extra Helm values for the installation. Do not put credentials here.
	// +optional
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	Values *apiextensionsv1.JSON `json:"values,omitempty"`
}

// Connection describes how to reach an existing component.
type Connection struct {
	// endpoint is the address of an existing component. Discovered when omitted.
	// Required if the component is outside the cluster or cannot be discovered.
	// +optional
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:Pattern=`^https?://[^\s/?#]+\S*$`
	Endpoint string `json:"endpoint,omitempty"`

	// authSecretRef references the credentials for an existing component.
	// +optional
	AuthSecretRef *SecretReference `json:"authSecretRef,omitempty"`
}

// Storage configures the persistent storage of a component that the policy installs.
type Storage struct {
	// retention is how long data is kept, in days (d), weeks (w) or years (y).
	// +optional
	// +kubebuilder:default="15d"
	// +kubebuilder:validation:MaxLength=16
	// +kubebuilder:validation:Pattern=`^[1-9][0-9]*[dwy]$`
	Retention string `json:"retention,omitempty"`

	// storageSize is the persistent volume size.
	// +optional
	// +kubebuilder:default="20Gi"
	// +kubebuilder:validation:XValidation:rule="quantity(string(self)).isGreaterThan(quantity('0'))",message="storageSize must be greater than 0"
	StorageSize *resource.Quantity `json:"storageSize,omitempty"`

	// storageClassName is the storage class for the volume. Uses the cluster default when omitted.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	StorageClassName string `json:"storageClassName,omitempty"`
}

// SecretReference references a Secret in the infrastructure namespace.
type SecretReference struct {
	// name of the Secret.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	Name string `json:"name"`
}

// PrometheusWriteMode is how metrics reach Prometheus.
// +kubebuilder:validation:Enum=RemoteWrite;Scrape
type PrometheusWriteMode string

const (
	// PrometheusWriteModeRemoteWrite sends metrics to Prometheus.
	PrometheusWriteModeRemoteWrite PrometheusWriteMode = "RemoteWrite"
	// PrometheusWriteModeScrape has Prometheus collect metrics through a ServiceMonitor.
	PrometheusWriteModeScrape PrometheusWriteMode = "Scrape"
)

// Prometheus configures the metrics store.
type Prometheus struct {
	Component  `json:",inline"`
	Connection `json:",inline"`
	Storage    `json:",inline"`

	// writeMode is RemoteWrite to send metrics to Prometheus, or Scrape to have it collect them through a ServiceMonitor.
	// +optional
	// +kubebuilder:default=RemoteWrite
	WriteMode PrometheusWriteMode `json:"writeMode,omitempty"`
}

// Loki configures the log store.
type Loki struct {
	Component  `json:",inline"`
	Connection `json:",inline"`
	Storage    `json:",inline"`
}

// Grafana configures the user interface for metrics and logs.
// +kubebuilder:validation:XValidation:rule="!has(self.mode) || self.mode != 'Existing' || has(self.authSecretRef)",message="authSecretRef is required when mode is Existing"
type Grafana struct {
	Component  `json:",inline"`
	Connection `json:",inline"`

	// adminSecretRef references the administrator credentials. Generated when omitted.
	// +optional
	AdminSecretRef *SecretReference `json:"adminSecretRef,omitempty"`

	// ingress exposes Grafana outside the cluster. Disabled when omitted.
	// +optional
	Ingress *Ingress `json:"ingress,omitempty"`
}

// Ingress configures access from outside the cluster.
type Ingress struct {
	// host is the DNS name that Grafana is served on.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	Host string `json:"host"`

	// className is the IngressClass to use. Uses the cluster default when omitted.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	ClassName string `json:"className,omitempty"`

	// tlsSecretName is the Secret with the TLS certificate for the host. TLS is off when omitted.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	TLSSecretName string `json:"tlsSecretName,omitempty"`
}

// ApplicationType selects the agent, standard metrics and dashboard for an app.
// +kubebuilder:validation:Enum=aspnetcore;dotnet;java;nodejs;python;sdk
type ApplicationType string

const (
	// ApplicationTypeASPNETCore is a superset of ApplicationTypeDotNet.
	ApplicationTypeASPNETCore ApplicationType = "aspnetcore"
	ApplicationTypeDotNet     ApplicationType = "dotnet"
	ApplicationTypeJava       ApplicationType = "java"
	ApplicationTypeNodeJS     ApplicationType = "nodejs"
	ApplicationTypePython     ApplicationType = "python"
	// ApplicationTypeSDK is for apps that already use an OpenTelemetry SDK.
	ApplicationTypeSDK ApplicationType = "sdk"
)

// Instrumentation configures the agents injected into labeled apps.
type Instrumentation struct {
	// defaultApplicationType is used for labeled apps that do not set their own application type.
	// Required unless every labeled app sets its own.
	// +optional
	DefaultApplicationType ApplicationType `json:"defaultApplicationType,omitempty"`

	// env holds extra environment variables for the injected agent.
	// +optional
	// +listType=map
	// +listMapKey=name
	Env []corev1.EnvVar `json:"env,omitempty"`
}

// Collector configures the OpenTelemetry Collector.
type Collector struct {
	// replicas is the number of collector replicas.
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	Replicas *int32 `json:"replicas,omitempty"`

	// resources are the CPU and memory requests and limits. Set by the operator when omitted.
	// +optional
	Resources *corev1.ResourceRequirements `json:"resources,omitempty"`
}

// Metrics configures metric collection.
type Metrics struct {
	// enabled turns metric collection on or off.
	// +optional
	// +kubebuilder:default=true
	Enabled *bool `json:"enabled,omitempty"`

	// interval is how often apps export metrics, in seconds (s), minutes (m) or hours (h).
	// +optional
	// +kubebuilder:default="60s"
	// +kubebuilder:validation:MaxLength=16
	// +kubebuilder:validation:Pattern=`^[1-9][0-9]*[smh]$`
	Interval string `json:"interval,omitempty"`

	// useStandardMetrics keeps only the standard metrics for the application type, plus include.
	// When false, everything the agent emits is kept.
	// +optional
	// +kubebuilder:default=true
	UseStandardMetrics *bool `json:"useStandardMetrics,omitempty"`

	// include lists extra metric names to keep.
	// +optional
	// +listType=set
	// +kubebuilder:validation:items:MinLength=1
	Include []string `json:"include,omitempty"`

	// exclude lists metric names to drop. Takes priority over include.
	// +optional
	// +listType=set
	// +kubebuilder:validation:items:MinLength=1
	Exclude []string `json:"exclude,omitempty"`

	// resourceAttributes are extra labels for every metric, such as team or environment.
	// +optional
	// +kubebuilder:validation:MaxProperties=64
	// +kubebuilder:validation:XValidation:rule="self.all(key, key != '')",message="resourceAttributes keys must not be empty"
	ResourceAttributes map[string]string `json:"resourceAttributes,omitempty"`
}

// LogSource is where logs are read from.
// +kubebuilder:validation:Enum=Stdout;OTLP
type LogSource string

const (
	// LogSourceStdout reads container output through a collector on each node.
	LogSourceStdout LogSource = "Stdout"
	// LogSourceOTLP uses logs exported by the agent or SDK.
	LogSourceOTLP LogSource = "OTLP"
)

// LogSeverity is an OpenTelemetry severity level.
// +kubebuilder:validation:Enum=Trace;Debug;Info;Warn;Error;Fatal
type LogSeverity string

const (
	LogSeverityTrace LogSeverity = "Trace"
	LogSeverityDebug LogSeverity = "Debug"
	LogSeverityInfo  LogSeverity = "Info"
	LogSeverityWarn  LogSeverity = "Warn"
	LogSeverityError LogSeverity = "Error"
	LogSeverityFatal LogSeverity = "Fatal"
)

// Logs configures log collection.
type Logs struct {
	// enabled turns log collection on or off.
	// +optional
	// +kubebuilder:default=true
	Enabled *bool `json:"enabled,omitempty"`

	// source is Stdout to read container output, or OTLP to use logs exported by the agent or SDK.
	// +optional
	// +kubebuilder:default=Stdout
	Source LogSource `json:"source,omitempty"`

	// minSeverity drops logs below this level. Logs with no recognizable level are kept.
	// +optional
	MinSeverity LogSeverity `json:"minSeverity,omitempty"`
}

// Dashboards configures the Grafana dashboards.
type Dashboards struct {
	// enabled turns dashboard creation on or off.
	// +optional
	// +kubebuilder:default=true
	Enabled *bool `json:"enabled,omitempty"`

	// folder is the Grafana folder for the dashboards.
	// +optional
	// +kubebuilder:default=OpenTelemetry
	// +kubebuilder:validation:MinLength=1
	Folder string `json:"folder,omitempty"`
}

// ComponentOrigin tells whether the operator installed a component or reused an existing one.
// +kubebuilder:validation:Enum=Installed;Existing
type ComponentOrigin string

const (
	// ComponentOriginInstalled means that this policy installed the component.
	ComponentOriginInstalled ComponentOrigin = "Installed"
	// ComponentOriginExisting means that the component was already there and is reused.
	ComponentOriginExisting ComponentOrigin = "Existing"
)

// ComponentStatus is the observed state of a component.
type ComponentStatus struct {
	// origin is Installed if this policy installed the component, or Existing if it is reused.
	// +optional
	Origin ComponentOrigin `json:"origin,omitempty"`

	// endpoint is the address of the component.
	// +optional
	Endpoint string `json:"endpoint,omitempty"`
}

// InfrastructureStatus is the observed state of the observability stack.
type InfrastructureStatus struct {
	// certManager is the observed state of cert-manager.
	// +optional
	CertManager *ComponentStatus `json:"certManager,omitempty"`

	// openTelemetryOperator is the observed state of the OpenTelemetry Operator.
	// +optional
	OpenTelemetryOperator *ComponentStatus `json:"openTelemetryOperator,omitempty"`

	// prometheus is the observed state of Prometheus.
	// +optional
	Prometheus *ComponentStatus `json:"prometheus,omitempty"`

	// loki is the observed state of Loki.
	// +optional
	Loki *ComponentStatus `json:"loki,omitempty"`

	// grafana is the observed state of Grafana.
	// +optional
	Grafana *ComponentStatus `json:"grafana,omitempty"`
}

// OpenTelemetryPolicyStatus defines the observed state of OpenTelemetryPolicy.
type OpenTelemetryPolicyStatus struct {
	// conditions represent the current state of the policy: one per component, plus an overall Ready.
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// infrastructure shows whether each component was installed or reused, and its address.
	// +optional
	Infrastructure *InfrastructureStatus `json:"infrastructure,omitempty"`

	// matchedWorkloads is the number of workloads using the policy.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MatchedWorkloads *int32 `json:"matchedWorkloads,omitempty"`

	// grafanaURL is the address of Grafana.
	// +optional
	GrafanaURL string `json:"grafanaURL,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Grafana",type=string,JSONPath=".status.grafanaURL"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// OpenTelemetryPolicy is the Schema for the opentelemetrypolicies API
type OpenTelemetryPolicy struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of OpenTelemetryPolicy
	// +required
	Spec OpenTelemetryPolicySpec `json:"spec"`

	// status defines the observed state of OpenTelemetryPolicy
	// +optional
	Status OpenTelemetryPolicyStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// OpenTelemetryPolicyList contains a list of OpenTelemetryPolicy
type OpenTelemetryPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []OpenTelemetryPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &OpenTelemetryPolicy{}, &OpenTelemetryPolicyList{})
		return nil
	})
}
