package v1alpha1

import (
	"os"
	"path/filepath"
	"testing"

	"sigs.k8s.io/yaml"
)

// The example files must match the types: unknown or misspelled fields fail.
func TestExamplesMatchTheTypes(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "fleet-config")
	for file, into := range map[string]any{
		"rollouts/kubernetes-1.37.2.yaml":        &Rollout{},
		"rollouts/ingress-gateway-2.8.1.yaml":    &Rollout{},
		"rendered/dc1-prod-07/fleetcluster.yaml": &FleetCluster{},
	} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.UnmarshalStrict(data, into); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}
