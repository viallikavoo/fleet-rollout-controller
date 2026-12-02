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

// RolloutSpec describes one change and the rules for rolling it out.
type RolloutSpec struct {
	// targetVersion is the version to roll out.
	// +kubebuilder:validation:MinLength=1
	TargetVersion string `json:"targetVersion"`

	// soak is how long a ring must stay healthy before the next ring starts.
	// +optional
	Soak metav1.Duration `json:"soak,omitempty"`

	// failureBudget halts the rollout when this many clusters have failed.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	// +optional
	FailureBudget int32 `json:"failureBudget,omitempty"`

	// maxInFlight is how many clusters may upgrade at once.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	// +optional
	MaxInFlight int32 `json:"maxInFlight,omitempty"`

	// deadline is when every cluster should be done.
	// +optional
	Deadline *metav1.Time `json:"deadline,omitempty"`

	// paused stops new assignments without halting the rollout.
	// +optional
	Paused bool `json:"paused,omitempty"`
}

// RolloutStatus is the controller's record of progress. It survives restarts.
type RolloutStatus struct {
	// currentRing is the ring being rolled out.
	// +optional
	CurrentRing int32 `json:"currentRing,omitempty"`

	// soakStartedAt is when the current ring finished and its soak began.
	// +optional
	SoakStartedAt *metav1.Time `json:"soakStartedAt,omitempty"`

	// halted is true once the failure budget is reached.
	// +optional
	Halted bool `json:"halted,omitempty"`

	// haltReason says why the rollout halted.
	// +optional
	HaltReason string `json:"haltReason,omitempty"`

	// Cluster counts per phase.
	// +optional
	Pending int32 `json:"pending,omitempty"`
	// +optional
	Upgrading int32 `json:"upgrading,omitempty"`
	// +optional
	Done int32 `json:"done,omitempty"`
	// +optional
	Failed int32 `json:"failed,omitempty"`
	// +optional
	Parked int32 `json:"parked,omitempty"`

	// conditions follow the Kubernetes convention.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Target",type=string,JSONPath=`.spec.targetVersion`
// +kubebuilder:printcolumn:name="Ring",type=integer,JSONPath=`.status.currentRing`
// +kubebuilder:printcolumn:name="Done",type=integer,JSONPath=`.status.done`
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=`.status.failed`
// +kubebuilder:printcolumn:name="Parked",type=integer,JSONPath=`.status.parked`
// +kubebuilder:printcolumn:name="Halted",type=boolean,JSONPath=`.status.halted`

// Rollout is the Schema for the rollouts API
type Rollout struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Rollout
	// +required
	Spec RolloutSpec `json:"spec"`

	// status defines the observed state of Rollout
	// +optional
	Status RolloutStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// RolloutList contains a list of Rollout
type RolloutList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Rollout `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Rollout{}, &RolloutList{})
		return nil
	})
}
