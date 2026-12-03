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
// It is the gate every cell reads from Git.
type RolloutSpec struct {
	// targetVersion is the version to roll out.
	// +kubebuilder:validation:MinLength=1
	TargetVersion string `json:"targetVersion"`

	// previousVersion is what rollback returns to. Leave empty for changes
	// that cannot be rolled back, such as a Kubernetes version.
	// +optional
	PreviousVersion string `json:"previousVersion,omitempty"`

	// allowedRing is the gate: only clusters in this ring or lower may be assigned.
	// +kubebuilder:validation:Minimum=0
	// +optional
	AllowedRing int32 `json:"allowedRing,omitempty"`

	// frozen stops every new assignment. Set by a person or by the fleet freeze job.
	// +optional
	Frozen bool `json:"frozen,omitempty"`

	// soak is how long a ring must stay healthy before it counts as soaked.
	// +optional
	Soak metav1.Duration `json:"soak,omitempty"`

	// failureBudget halts the rollout when this many clusters have failed.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	// +optional
	FailureBudget int32 `json:"failureBudget,omitempty"`

	// failAfter is how long a cluster may stay unhealthy after it starts
	// upgrading before it counts as failed.
	// +kubebuilder:default="10m"
	// +optional
	FailAfter metav1.Duration `json:"failAfter,omitempty"`

	// maxInFlight is how many clusters may upgrade at once.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	// +optional
	MaxInFlight int32 `json:"maxInFlight,omitempty"`

	// deadline is when every cluster should be done.
	// +optional
	Deadline *metav1.Time `json:"deadline,omitempty"`
}

// RolloutStatus is the controller's record of progress. It survives restarts.
type RolloutStatus struct {
	// soakedRings lists the rings that have stayed healthy for the soak time.
	// +listType=set
	// +optional
	SoakedRings []int32 `json:"soakedRings,omitempty"`

	// soakStart is when every cluster inside the gate became done. It is
	// cleared when one stops being done, so the soak starts again.
	// +optional
	SoakStart *metav1.Time `json:"soakStart,omitempty"`

	// lastPass is when the controller last looked at this rollout. A long gap
	// means health was not watched, so the soak starts again.
	// +optional
	LastPass *metav1.Time `json:"lastPass,omitempty"`

	// soakRing is the ring the soak timer belongs to. A new gate starts a new soak.
	// +optional
	SoakRing int32 `json:"soakRing,omitempty"`

	// overdue is true when the deadline has passed and clusters are not all done.
	// +optional
	Overdue bool `json:"overdue,omitempty"`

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
// +kubebuilder:printcolumn:name="Gate",type=integer,JSONPath=`.spec.allowedRing`
// +kubebuilder:printcolumn:name="Frozen",type=boolean,JSONPath=`.spec.frozen`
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
