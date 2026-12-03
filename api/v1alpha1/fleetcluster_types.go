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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// FleetClusterSpec is what the platform wants for one cluster.
type FleetClusterSpec struct {
	// site is the data center or cloud region the cluster lives in.
	// +kubebuilder:validation:MinLength=1
	Site string `json:"site"`

	// provider is where the cluster runs.
	// +kubebuilder:validation:Enum=onprem;aws
	Provider string `json:"provider"`

	// ring orders the cluster in a rollout. Ring 0 goes first.
	// +kubebuilder:validation:Minimum=0
	Ring int32 `json:"ring"`

	// desiredVersion is set by the rollout controller, one cluster at a time.
	// +optional
	DesiredVersion string `json:"desiredVersion,omitempty"`
}

// FleetClusterStatus is what the cluster last reported.
type FleetClusterStatus struct {
	// observedVersion is the version the cluster runs.
	// +optional
	ObservedVersion string `json:"observedVersion,omitempty"`

	// unhealthySince is when the cluster began reporting unhealthy. Empty while healthy.
	// +optional
	UnhealthySince *metav1.Time `json:"unhealthySince,omitempty"`

	// lastSeen is when the cluster last reported. Old means unreachable.
	// +optional
	LastSeen *metav1.Time `json:"lastSeen,omitempty"`

	// phase is where the cluster is in the current rollout.
	// +kubebuilder:validation:Enum=Pending;Upgrading;Done;Failed;Parked
	// +optional
	Phase string `json:"phase,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Site",type=string,JSONPath=`.spec.site`
// +kubebuilder:printcolumn:name="Ring",type=integer,JSONPath=`.spec.ring`
// +kubebuilder:printcolumn:name="Desired",type=string,JSONPath=`.spec.desiredVersion`
// +kubebuilder:printcolumn:name="Observed",type=string,JSONPath=`.status.observedVersion`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`

// FleetCluster is the Schema for the fleetclusters API
type FleetCluster struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of FleetCluster
	// +required
	Spec FleetClusterSpec `json:"spec"`

	// status defines the observed state of FleetCluster
	// +optional
	Status FleetClusterStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// FleetClusterList contains a list of FleetCluster
type FleetClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []FleetCluster `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &FleetCluster{}, &FleetClusterList{})
		return nil
	})
}
