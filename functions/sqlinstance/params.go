package main

import (
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// networkIDLabel selects the subnets and the security group of the Network with
// the same id.
const networkIDLabel = "networks.aws.platform.upbound.io/network-id"

// parameters are the XR's spec.parameters, checked and defaulted. An empty value
// is passed on as it is, except where a comment says otherwise.
type parameters struct {
	region             string
	networkID          string
	providerConfigName string   // "default" if missing or empty
	managementPolicies []string // ["*"] if missing or empty

	engine               string
	engineVersion        string
	instanceClass        string
	storageGB            int
	publiclyAccessible   bool
	passwordSecretName   string
	passwordSecretKey    string
	autoGeneratePassword *bool // nil if missing: the field is then left out
}

func parseParameters(in *platformawsv1alpha1.SQLInstanceSpecParameters) (*parameters, error) {
	network := ptr.Deref(in.NetworkRef, platformawsv1alpha1.SQLInstanceSpecParametersNetworkRef{})
	password := ptr.Deref(in.PasswordSecretRef, platformawsv1alpha1.SQLInstanceSpecParametersPasswordSecretRef{})

	var missing []string
	for _, required := range []struct {
		name string
		set  bool
	}{
		{"region", in.Region != nil},
		{"engine", in.Engine != nil},
		{"engineVersion", in.EngineVersion != nil},
		{"storageGB", in.StorageGB != nil},
		{"networkRef.id", network.ID != nil},
		{"passwordSecretRef.name", password.Name != nil},
		{"passwordSecretRef.key", password.Key != nil},
	} {
		if !required.set {
			missing = append(missing, "spec.parameters."+required.name)
		}
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("required but not set: %s", strings.Join(missing, ", "))
	}

	p := &parameters{
		region:               *in.Region,
		networkID:            *network.ID,
		providerConfigName:   ptr.Deref(in.ProviderConfigName, ""),
		engine:               string(*in.Engine),
		engineVersion:        *in.EngineVersion,
		instanceClass:        ptr.Deref(in.InstanceClass, "db.t3.micro"),
		storageGB:            *in.StorageGB,
		publiclyAccessible:   ptr.Deref(in.PubliclyAccessible, false),
		passwordSecretName:   *password.Name,
		passwordSecretKey:    *password.Key,
		autoGeneratePassword: in.AutoGeneratePassword,
	}
	if p.providerConfigName == "" {
		p.providerConfigName = "default"
	}
	for _, m := range ptr.Deref(in.ManagementPolicies, nil) {
		p.managementPolicies = append(p.managementPolicies, string(m))
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{"*"}
	}
	return p, nil
}

func (p *parameters) networkLabels() *map[string]string {
	return &map[string]string{networkIDLabel: p.networkID}
}

// policies converts the management policies to a model's enum type.
func policies[T ~string](p *parameters) *[]T {
	out := make([]T, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}

// providerConfigRef refers to the XR's ProviderConfig, in the type of the model
// it is used in.
func providerConfigRef[T ~struct {
	Kind *string `json:"kind,omitempty"`
	Name *string `json:"name,omitempty"`
}](p *parameters) *T {
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(p.providerConfigName)}
}
