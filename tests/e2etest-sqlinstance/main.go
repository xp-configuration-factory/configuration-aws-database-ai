// Package main generates the E2ETest for SQLInstance: a network with a MariaDB and a PostgreSQL
// SQLInstance in it, applied and waited for until Ready, then deleted. The ProviderConfig
// authenticates through Upbound web identity, so the test runs on an Upbound Space and holds no
// real credential.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	awsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/v1beta1"
	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

const (
	namespace      = "default"
	region         = "us-west-2"
	networkID      = "e2e-aws-database-ai"
	providerConfig = "default"
)

func main() {
	initResources := resourcesToItems[metav1alpha1.E2ETestSpecInitResourcesItem](noDefaultActivation())

	// With this label and a Claude API key, the package's operation scales the instances of the
	// namespace database-team. This test has neither the key nor that namespace.
	mariadb := sqlInstance("e2e-aws-database-ai-mariadb", platformawsv1alpha1.SQLInstanceSpecParametersEnginemariadb, "10.11", "mariadbsecret")
	mariadb.Metadata.Labels = &map[string]string{"scale": "me"}
	postgres := sqlInstance("e2e-aws-database-ai-postgres", platformawsv1alpha1.SQLInstanceSpecParametersEnginepostgres, "18", "psqlsecret")
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](mariadb, postgres, network())

	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](
		awsv1beta1.ProviderConfig{
			APIVersion: ptr.To(awsv1beta1.ProviderConfigAPIVersionawsMUpboundIoV1Beta1),
			Kind:       ptr.To(awsv1beta1.ProviderConfigKindProviderConfig),
			Metadata:   &metav1.ObjectMeta{Name: ptr.To(providerConfig), Namespace: ptr.To(namespace)},
			Spec: &awsv1beta1.ProviderConfigSpec{
				Credentials: &awsv1beta1.ProviderConfigSpecCredentials{
					Source: ptr.To(awsv1beta1.ProviderConfigSpecCredentialsSourceUpbound),
					Upbound: &awsv1beta1.ProviderConfigSpecCredentialsUpbound{
						WebIdentity: &awsv1beta1.ProviderConfigSpecCredentialsUpboundWebIdentity{
							RoleARN: ptr.To("arn:aws:iam::609897127049:role/solutions-e2e-provider-aws"),
						},
					},
				},
			},
		},
		metricsCredentials(),
	)

	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("sqlinstances")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version:     ptr.To("2.5.0-up.2"),
				State:       ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone)},
			},
			DefaultConditions:     &[]string{"Ready"}, // condition types, never expressions
			InitResources:         &initResources,
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SetupTimeoutSeconds:   ptr.To(600),
			TimeoutSeconds:        ptr.To(4500),
			CleanupTimeoutSeconds: ptr.To(600),
			SkipDelete:            ptr.To(false),
		},
	}
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// noDefaultActivation switches off the default policy, which activates every managed resource type:
// the databases become Ready only if this package's own policy activates all they compose. The network
// package ships its own.
func noDefaultActivation() map[string]any {
	return map[string]any{
		"apiVersion": "apiextensions.crossplane.io/v1alpha1",
		"kind":       "ManagedResourceActivationPolicy",
		"metadata":   map[string]any{"name": "default"},
		"spec":       map[string]any{"activate": []string{""}},
	}
}

// metricsCredentials is the Secret the metrics step reads. Without it the composition fails and
// composes nothing. It holds the example key of AWS's documentation, as ../test-credentials.yaml does:
// AWS refuses it, so the metrics stay empty and the rest works.
func metricsCredentials() map[string]any {
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata":   map[string]any{"name": "aws-creds", "namespace": "crossplane-system"},
		"type":       "Opaque",
		"data": map[string]any{
			"credentials": "W2RlZmF1bHRdCmF3c19hY2Nlc3Nfa2V5X2lkID0gQUtJQUlPU0ZPRE5ON0VYQU1QTEUKYXdzX3NlY3JldF9hY2Nlc3Nfa2V5ID0gd0phbHJYVXRuRkVNSS9LN01ERU5HL2JQeFJmaUNZRVhBTVBMRUtFWQ==",
		},
	}
}

// sqlInstance generates its master password into the Secret secret, which the test doesn't create.
// Its name is also the database's identifier in AWS, which is unique per account and region.
func sqlInstance(name string, engine platformawsv1alpha1.SQLInstanceSpecParametersEngine, version, secret string) platformawsv1alpha1.SQLInstance {
	return platformawsv1alpha1.SQLInstance{
		APIVersion: ptr.To(platformawsv1alpha1.SQLInstanceAPIVersionawsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformawsv1alpha1.SQLInstanceKindSQLInstance),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To(namespace)},
		Spec: &platformawsv1alpha1.SQLInstanceSpec{
			Crossplane: &platformawsv1alpha1.SQLInstanceSpecCrossplane{
				CompositionSelector: &platformawsv1alpha1.SQLInstanceSpecCrossplaneCompositionSelector{
					MatchLabels: &map[string]string{"type": "rds-metrics"},
				},
			},
			Parameters: &platformawsv1alpha1.SQLInstanceSpecParameters{
				Region:               ptr.To(region),
				Engine:               ptr.To(engine),
				EngineVersion:        ptr.To(version),
				StorageGB:            ptr.To(5),
				InstanceClass:        ptr.To("db.t3.micro"),
				AutoGeneratePassword: ptr.To(true),
				PubliclyAccessible:   ptr.To(false),
				PasswordSecretRef: &platformawsv1alpha1.SQLInstanceSpecParametersPasswordSecretRef{
					Name: ptr.To(secret),
					Key:  ptr.To("password"),
				},
				NetworkRef:         &platformawsv1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To(networkID)},
				ManagementPolicies: &[]platformawsv1alpha1.SQLInstanceSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

// network is the network both databases are placed in, with a public and a private subnet in each of
// two availability zones: a DB subnet group needs subnets in at least two. All but the id and the
// region are the defaults of the Network API.
func network() platformawsv1alpha1.Network {
	return platformawsv1alpha1.Network{
		APIVersion: ptr.To(platformawsv1alpha1.NetworkAPIVersionawsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformawsv1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(networkID), Namespace: ptr.To(namespace)},
		Spec: &platformawsv1alpha1.NetworkSpec{
			Parameters: &platformawsv1alpha1.NetworkSpecParameters{
				ID:           ptr.To(networkID),
				Region:       ptr.To(region),
				VpcCidrBlock: ptr.To("192.168.0.0/16"),
				Subnets: &[]platformawsv1alpha1.NetworkSpecParametersSubnetsItem{
					subnet("us-west-2a", "192.168.0.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypepublic),
					subnet("us-west-2b", "192.168.64.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypepublic),
					subnet("us-west-2a", "192.168.128.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypeprivate),
					subnet("us-west-2b", "192.168.192.0/18", platformawsv1alpha1.NetworkSpecParametersSubnetsItemTypeprivate),
				},
				ManagementPolicies: &[]platformawsv1alpha1.NetworkSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

func subnet(zone, cidr string, kind platformawsv1alpha1.NetworkSpecParametersSubnetsItemType) platformawsv1alpha1.NetworkSpecParametersSubnetsItem {
	return platformawsv1alpha1.NetworkSpecParametersSubnetsItem{
		AvailabilityZone: ptr.To(zone),
		CidrBlock:        ptr.To(cidr),
		Type:             ptr.To(kind),
	}
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
