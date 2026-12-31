// Package main generates the composition tests for SQLInstance.
package main

import (
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

func main() {
	tests := []metav1alpha1.CompositionTest{
		testMySQL(),
		testPostgres(),
		testDefaults(),
		testParameters(),
		testEmptyValues(),
		testConnectionSecretUnpublished("postgres", "17"),
		testConnectionSecretUnpublished("mariadb", "11.4"),
		testConnectionSecretPublished(),
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func testMySQL() metav1alpha1.CompositionTest {
	want := database{
		name:                 "rds-metrics-database-ai-mysql",
		namespace:            "database-team",
		region:               "us-west-2",
		engine:               "mariadb",
		engineVersion:        "10.11",
		instanceClass:        "db.t3.micro",
		storageGB:            5,
		autoGeneratePassword: ptr.To(true),
		publiclyAccessible:   true,
		passwordSecretName:   "mariadbsecret",
		passwordSecretKey:    "password",
		networkID:            "rds-metrics-database-ai-scale",
		providerConfigName:   "default",
		managementPolicies:   []string{"*"},
	}
	return exampleTest("test-mysql", "examples/mariadb-xr-rds-metrics.yaml", want.expectations(map[string]any{
		"autoGeneratePassword": true,
		"engine":               "mariadb",
		"engineVersion":        "10.11",
		"instanceClass":        "db.t3.micro",
		"managementPolicies":   []any{"*"},
		"networkRef":           map[string]any{"id": "rds-metrics-database-ai-scale"},
		"passwordSecretRef":    map[string]any{"name": "mariadbsecret", "key": "password"},
		"providerConfigName":   "default",
		"publiclyAccessible":   true,
		"region":               "us-west-2",
		"storageGB":            5,
	}))
}

func testPostgres() metav1alpha1.CompositionTest {
	want := database{
		name:                 "rds-metrics-database-ai-postgres",
		namespace:            "database-team",
		region:               "us-west-2",
		engine:               "postgres",
		engineVersion:        "18",
		instanceClass:        "db.t3.micro",
		storageGB:            5,
		autoGeneratePassword: ptr.To(true),
		passwordSecretName:   "psqlsecret",
		passwordSecretKey:    "password",
		networkID:            "rds-metrics-database-ai-scale",
		providerConfigName:   "default",
		managementPolicies:   []string{"*"},
	}
	return exampleTest("test-postgres", "examples/postgres-xr-rds-metrics.yaml", want.expectations(map[string]any{
		"autoGeneratePassword": true,
		"engine":               "postgres",
		"engineVersion":        "18",
		"instanceClass":        "db.t3.micro",
		"managementPolicies":   []any{"*"},
		"networkRef":           map[string]any{"id": "rds-metrics-database-ai-scale"},
		"passwordSecretRef":    map[string]any{"name": "psqlsecret", "key": "password"},
		"providerConfigName":   "default",
		"publiclyAccessible":   false,
		"region":               "us-west-2",
		"storageGB":            5,
	}))
}

// testDefaults sets only what the API requires. autoGeneratePassword has no default: without it in the
// SQLInstance, the instance doesn't have the field either.
func testDefaults() metav1alpha1.CompositionTest {
	want := database{
		name:               "plain",
		namespace:          "team-a",
		region:             "eu-north-1",
		engine:             "postgres",
		engineVersion:      "16",
		storageGB:          30,
		passwordSecretName: "plain-password",
		passwordSecretKey:  "pw",
		networkID:          "network-plain",
		// Not in the XR: the defaults.
		instanceClass:      "db.t3.micro",
		publiclyAccessible: false,
		providerConfigName: "default",
		managementPolicies: []string{"*"},
	}
	return inlineTest("test-defaults", sqlInstance("plain", "team-a", map[string]any{
		"engine":            "postgres",
		"engineVersion":     "16",
		"networkRef":        map[string]any{"id": "network-plain"},
		"passwordSecretRef": map[string]any{"name": "plain-password", "key": "pw"},
		"region":            "eu-north-1",
		"storageGB":         30,
	}), want.expectations(nil))
}

// testParameters sets every parameter to a value that is neither the default nor the one of an example,
// except engine and publiclyAccessible: the examples have both of their values.
func testParameters() metav1alpha1.CompositionTest {
	want := database{
		name:                 "orders",
		namespace:            "team-a",
		region:               "eu-central-1",
		engine:               "mariadb",
		engineVersion:        "11.4",
		instanceClass:        "db.m7g.large",
		storageGB:            42,
		autoGeneratePassword: ptr.To(false),
		publiclyAccessible:   true,
		passwordSecretName:   "orders-password",
		passwordSecretKey:    "admin",
		networkID:            "network-7",
		providerConfigName:   "other",
		managementPolicies:   []string{"Observe"},
	}
	return inlineTest("test-parameters", sqlInstance("orders", "team-a", map[string]any{
		"autoGeneratePassword": false,
		"engine":               "mariadb",
		"engineVersion":        "11.4",
		"instanceClass":        "db.m7g.large",
		"managementPolicies":   []any{"Observe"},
		"networkRef":           map[string]any{"id": "network-7"},
		"passwordSecretRef":    map[string]any{"name": "orders-password", "key": "admin", "namespace": "elsewhere"},
		"providerConfigName":   "other",
		"publiclyAccessible":   true,
		"region":               "eu-central-1",
		"storageGB":            42,
	}), want.expectations(nil))
}

// testEmptyValues: an empty list of policies or name of a ProviderConfig counts as not set; the other
// empty values are passed on.
func testEmptyValues() metav1alpha1.CompositionTest {
	want := database{
		name:               "empty",
		namespace:          "team-a",
		engine:             "postgres",
		providerConfigName: "default",
		managementPolicies: []string{"*"},
	}
	return inlineTest("test-empty-values", sqlInstance("empty", "team-a", map[string]any{
		"engine":             "postgres",
		"engineVersion":      "",
		"instanceClass":      "",
		"managementPolicies": []any{},
		"networkRef":         map[string]any{"id": ""},
		"passwordSecretRef":  map[string]any{"name": "", "key": ""},
		"providerConfigName": "",
		"region":             "",
		"storageGB":          0,
	}), want.expectations(nil))
}

// testConnectionSecretUnpublished: the instance exists, but has no status and no connection details yet. The
// Secret has no key for what is missing, whatever the engine.
func testConnectionSecretUnpublished(engine, engineVersion string) metav1alpha1.CompositionTest {
	name := "unpublished-" + engine
	test := inlineTest("test-connection-secret-"+name, observedSQLInstance(name, engine, engineVersion), []metav1alpha1.CompositionTestSpecAssertResourcesItem{
		waiting(rendered(name, observedNamespace, nil)),
		connectionSecret(name, observedNamespace, map[string][]byte{"username": []byte("observed-user")}),
	})
	instance := observed("Instance", "rds-instance")
	instance["spec"] = map[string]any{
		"forProvider": map[string]any{"region": "eu-west-1", "username": "observed-user"},
	}
	test.Spec.ExtraResources = &[]metav1alpha1.CompositionTestSpecExtraResourcesItem{
		observed("SubnetGroup", "compositeSQLInstanceDbSubnetGroup"),
		instance,
	}
	return test
}

// testConnectionSecretPublished: the instance is ready and its connection details are published.
func testConnectionSecretPublished() metav1alpha1.CompositionTest {
	composite := rendered("published", observedNamespace, nil)
	composite["status"].(map[string]any)[readyStatus] = "True"
	test := inlineTest("test-connection-secret-published", observedSQLInstance("published", "postgres", "17"), []metav1alpha1.CompositionTestSpecAssertResourcesItem{
		composite,
		connectionSecret("published", observedNamespace, map[string][]byte{
			"endpoint": []byte("published.example.org:5432"),
			"host":     []byte("published.example.org"),
			"password": []byte("observed-password-value"),
			"port":     []byte("5432"),
			"username": []byte("observed-user"),
		}),
	})
	subnetGroup := observed("SubnetGroup", "compositeSQLInstanceDbSubnetGroup")
	subnetGroup["status"] = map[string]any{"conditions": readyConditions()}
	instance := observed("Instance", "rds-instance")
	instance["spec"] = map[string]any{
		"forProvider":                map[string]any{"region": "eu-west-1", "username": "observed-user"},
		"writeConnectionSecretToRef": map[string]any{"name": "published-rds-conn"},
	}
	instance["status"] = map[string]any{
		"conditions": readyConditions(),
		"atProvider": map[string]any{
			"address":  "published.example.org",
			"endpoint": "published.example.org:5432",
			"port":     5432,
		},
	}
	test.Spec.ExtraResources = &[]metav1alpha1.CompositionTestSpecExtraResourcesItem{
		subnetGroup,
		instance,
		// The connection details of the instance, as the provider writes them.
		{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   map[string]any{"name": "published-rds-conn", "namespace": observedNamespace},
			"type":       "connection.crossplane.io/v1alpha1",
			"data":       map[string][]byte{"password": []byte("observed-password-value")},
		},
	}
	return test
}

// exampleTest renders a shipped example.
func exampleTest(name, xrPath string, want []metav1alpha1.CompositionTestSpecAssertResourcesItem) metav1alpha1.CompositionTest {
	test := compositionTest(name, want)
	test.Spec.XrPath = ptr.To(xrPath)
	return test
}

func inlineTest(name string, xr map[string]any, want []metav1alpha1.CompositionTestSpecAssertResourcesItem) metav1alpha1.CompositionTest {
	test := compositionTest(name, want)
	test.Spec.Xr = &xr
	return test
}

func compositionTest(name string, want []metav1alpha1.CompositionTestSpecAssertResourcesItem) metav1alpha1.CompositionTest {
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources: &want,
			CompositionPath: ptr.To("apis/composition-rds-metrics.yaml"),
			XrdPath:         ptr.To("apis/definition.yaml"),
			// The metrics step ends the render without these. They are not valid in AWS, so the metrics
			// stay empty.
			FunctionCredentialsPath: ptr.To("tests/test-credentials.yaml"),
			TimeoutSeconds:          ptr.To(60),
			Validate:                ptr.To(false),
		},
	}
}
