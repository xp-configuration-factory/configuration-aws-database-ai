package main

import (
	"encoding/json"
	"fmt"

	"k8s.io/utils/ptr"

	corev1 "dev.upbound.io/models/io/k8s/core/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	rdsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/rds/v1beta1"
)

// A key in parentheses is an expression on the rendered object. That is how a test asserts that a field
// is absent or how long a list is. A model can't carry such a key, so every expectation ends up as a map.
const (
	readyStatus  = "(conditions[?type == 'Ready'] | [0].status)"
	readyMessage = "(conditions[?type == 'Ready'] | [0].message)"
)

// database is what a test expects of the resources composed from an SQLInstance.
type database struct {
	name, namespace      string
	region               string
	engine               string
	engineVersion        string
	instanceClass        string
	storageGB            int
	autoGeneratePassword *bool // nil: the instance doesn't have the field
	publiclyAccessible   bool
	passwordSecretName   string
	passwordSecretKey    string
	networkID            string
	providerConfigName   string
	managementPolicies   []string
}

// expectations are the SQLInstance, with these parameters, and all it composes before anything is
// observed.
func (d database) expectations(parameters map[string]any) []metav1alpha1.CompositionTestSpecAssertResourcesItem {
	return []metav1alpha1.CompositionTestSpecAssertResourcesItem{
		waiting(rendered(d.name, d.namespace, parameters)),
		d.subnetGroup(),
		d.instance(),
		connectionSecret(d.name, d.namespace, nil),
	}
}

func (d database) subnetGroup() map[string]any {
	want := composed(rdsv1beta1.SubnetGroup{
		APIVersion: ptr.To(rdsv1beta1.SubnetGroupAPIVersionrdsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(rdsv1beta1.SubnetGroupKindSubnetGroup),
		Spec: &rdsv1beta1.SubnetGroupSpec{
			ManagementPolicies: policies[rdsv1beta1.SubnetGroupSpecManagementPoliciesItem](d.managementPolicies),
			ProviderConfigRef:  &rdsv1beta1.SubnetGroupSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To(d.providerConfigName)},
			ForProvider: &rdsv1beta1.SubnetGroupSpecForProvider{
				Region:           ptr.To(d.region),
				Description:      ptr.To("An excellent formation of subnetworks."),
				SubnetIDSelector: &rdsv1beta1.SubnetGroupSpecForProviderSubnetIDSelector{MatchLabels: d.networkLabels()},
			},
		},
	}, "compositeSQLInstanceDbSubnetGroup", d.name, d.namespace)
	want["metadata"].(map[string]any)["generateName"] = d.name + "-"
	return want
}

func (d database) instance() map[string]any {
	want := composed(rdsv1beta1.Instance{
		APIVersion: ptr.To(rdsv1beta1.InstanceAPIVersionrdsAwsMUpboundIoV1Beta1),
		Kind:       ptr.To(rdsv1beta1.InstanceKindInstance),
		Spec: &rdsv1beta1.InstanceSpec{
			ManagementPolicies: policies[rdsv1beta1.InstanceSpecManagementPoliciesItem](d.managementPolicies),
			ProviderConfigRef:  &rdsv1beta1.InstanceSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To(d.providerConfigName)},
			ForProvider: &rdsv1beta1.InstanceSpecForProvider{
				Region:                    ptr.To(d.region),
				Identifier:                ptr.To(d.name),
				Engine:                    ptr.To(d.engine),
				EngineVersion:             ptr.To(d.engineVersion),
				InstanceClass:             ptr.To(d.instanceClass),
				AllocatedStorage:          ptr.To(float32(d.storageGB)),
				DBName:                    ptr.To("upbound"),
				Username:                  ptr.To("masteruser"),
				AutoGeneratePassword:      d.autoGeneratePassword,
				PubliclyAccessible:        ptr.To(d.publiclyAccessible),
				ApplyImmediately:          ptr.To(true),
				SkipFinalSnapshot:         ptr.To(true),
				DBSubnetGroupNameSelector: &rdsv1beta1.InstanceSpecForProviderDBSubnetGroupNameSelector{MatchControllerRef: ptr.To(true)},
				PasswordSecretRef: &rdsv1beta1.InstanceSpecForProviderPasswordSecretRef{
					Name: ptr.To(d.passwordSecretName),
					Key:  ptr.To(d.passwordSecretKey),
				},
				VpcSecurityGroupIDSelector: &rdsv1beta1.InstanceSpecForProviderVpcSecurityGroupIDSelector{MatchLabels: d.networkLabels()},
			},
			WriteConnectionSecretToRef: &rdsv1beta1.InstanceSpecWriteConnectionSecretToRef{Name: ptr.To(d.name + "-rds-conn")},
		},
	}, "rds-instance", d.name, d.namespace)
	want["metadata"].(map[string]any)["generateName"] = d.name + "-"
	forProvider := want["spec"].(map[string]any)["forProvider"].(map[string]any)
	// The password is read from the namespace of the SQLInstance, whatever its passwordSecretRef says.
	forProvider["passwordSecretRef"].(map[string]any)["(namespace == null)"] = true
	if d.autoGeneratePassword == nil {
		forProvider["(autoGeneratePassword == null)"] = true
	}
	return want
}

func (d database) networkLabels() *map[string]string {
	return &map[string]string{"networks.aws.platform.upbound.io/network-id": d.networkID}
}

// connectionSecret has exactly the keys of data: none until the instance is observed.
func connectionSecret(name, namespace string, data map[string][]byte) map[string]any {
	secret := corev1.Secret{
		APIVersion: ptr.To(corev1.SecretAPIVersionV1),
		Kind:       ptr.To(corev1.SecretKindSecret),
		Type:       ptr.To("connection.crossplane.io/v1alpha1"),
	}
	if len(data) > 0 {
		secret.Data = &data
	}
	want := composed(secret, "connection-secret", name, namespace)
	want["metadata"].(map[string]any)["name"] = name + "-connection"
	want["(length(keys(data)))"] = len(data)
	return want
}

// composed adds to a model the metadata of a resource that the SQLInstance name composes under
// resourceName.
func composed(model any, resourceName, name, namespace string) map[string]any {
	want := toMap(model)
	want["metadata"] = map[string]any{
		"namespace":   namespace,
		"annotations": map[string]any{"crossplane.io/composition-resource-name": resourceName},
		"labels":      map[string]any{"crossplane.io/composite": name},
		// The external name is the provider's to set.
		`(annotations."crossplane.io/external-name" == null)`: true,
	}
	return want
}

func sqlInstance(name, namespace string, parameters map[string]any) map[string]any {
	if parameters == nil {
		parameters = map[string]any{}
	}
	return map[string]any{
		"apiVersion": "aws.platform.upbound.io/v1alpha1",
		"kind":       "SQLInstance",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       map[string]any{"parameters": parameters},
	}
}

// rendered is what every SQLInstance has after a render with exactly the three composed resources. The
// region of the metrics is the one in the composition, not the one of the database.
func rendered(name, namespace string, parameters map[string]any) map[string]any {
	want := sqlInstance(name, namespace, parameters)
	want["spec"].(map[string]any)["crossplane"] = map[string]any{"(length(resourceRefs))": 3}
	want["status"] = map[string]any{
		"performanceMetrics": map[string]any{"databaseName": name, "region": "us-west-2"},
	}
	return want
}

// waiting adds that the SQLInstance isn't ready. The connection Secret is ready from the start, so it is
// not in the list.
func waiting(want map[string]any) map[string]any {
	status := want["status"].(map[string]any)
	status[readyStatus] = "False"
	status[readyMessage] = "Unready resources: compositeSQLInstanceDbSubnetGroup, rds-instance"
	return want
}

// policies converts management policies to a model's enum type.
func policies[T ~string](names []string) *[]T {
	out := make([]T, len(names))
	for i, n := range names {
		out[i] = T(n)
	}
	return &out
}

// toMap converts a model to a map through JSON, which leaves out the fields that aren't set.
func toMap(model any) map[string]any {
	var m map[string]any
	bs, err := json.Marshal(model)
	if err == nil {
		err = json.Unmarshal(bs, &m)
	}
	if err != nil {
		panic(fmt.Sprintf("converting %T: %v", model, err))
	}
	return m
}
