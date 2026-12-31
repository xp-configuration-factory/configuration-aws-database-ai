package main

// Mocks count as observed only if spec.crossplane.resourceRefs of the SQLInstance names them, they are in
// its namespace, and no other composite resource owns them. They are in extraResources, not in
// observedResources: from those, up writes references with a namespace into the SQLInstance, a field that
// they don't have in a namespaced API, and the function's typed model rejects it.

const (
	observedNamespace   = "team-b"
	observedInstance    = "observed-instance"
	observedSubnetGroup = "observed-subnet-group"
)

// observedSQLInstance refers to an instance and a subnet group that exist already.
func observedSQLInstance(name, engine, engineVersion string) map[string]any {
	xr := sqlInstance(name, observedNamespace, map[string]any{
		"region":            "eu-west-1",
		"engine":            engine,
		"engineVersion":     engineVersion,
		"storageGB":         20,
		"networkRef":        map[string]any{"id": "network-observed"},
		"passwordSecretRef": map[string]any{"name": "observed-password", "key": "password"},
	})
	xr["spec"].(map[string]any)["crossplane"] = map[string]any{"resourceRefs": []any{
		map[string]any{"apiVersion": "rds.aws.m.upbound.io/v1beta1", "kind": "Instance", "name": observedInstance},
		map[string]any{"apiVersion": "rds.aws.m.upbound.io/v1beta1", "kind": "SubnetGroup", "name": observedSubnetGroup},
	}}
	return xr
}

// observed is the existing Instance or SubnetGroup, composed under resourceName.
func observed(kind, resourceName string) map[string]any {
	name := observedInstance
	if kind == "SubnetGroup" {
		name = observedSubnetGroup
	}
	return map[string]any{
		"apiVersion": "rds.aws.m.upbound.io/v1beta1",
		"kind":       kind,
		"metadata": map[string]any{
			"name":        name,
			"namespace":   observedNamespace,
			"annotations": map[string]any{"crossplane.io/composition-resource-name": resourceName},
		},
	}
}

func readyConditions() []any {
	return []any{
		map[string]any{"type": "Ready", "status": "True", "reason": "Available", "lastTransitionTime": "2026-01-01T00:00:00Z"},
		map[string]any{"type": "Synced", "status": "True", "reason": "ReconcileSuccess", "lastTransitionTime": "2026-01-01T00:00:00Z"},
	}
}
