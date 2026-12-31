package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	rdsv1beta1 "dev.upbound.io/models/io/upbound/m/aws/rds/v1beta1"
)

// instance is the RDS database instance.
type instance struct{ noValidate }

func (instance) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyInstance: &rdsv1beta1.Instance{
			APIVersion: ptr.To(rdsv1beta1.InstanceAPIVersionrdsAwsMUpboundIoV1Beta1),
			Kind:       ptr.To(rdsv1beta1.InstanceKindInstance),
			Spec: &rdsv1beta1.InstanceSpec{
				ManagementPolicies: policies[rdsv1beta1.InstanceSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[rdsv1beta1.InstanceSpecProviderConfigRef](in.parameters),
				ForProvider: &rdsv1beta1.InstanceSpecForProvider{
					Region: ptr.To(in.region),
					// The database's name in AWS, which the metrics are looked up by.
					// Another identifier is another database.
					Identifier:                ptr.To(in.name),
					Engine:                    ptr.To(in.engine),
					EngineVersion:             ptr.To(in.engineVersion),
					InstanceClass:             ptr.To(in.instanceClass),
					AllocatedStorage:          ptr.To(float32(in.storageGB)), // a float in the provider's model
					DBName:                    ptr.To("upbound"),
					Username:                  ptr.To("masteruser"),
					AutoGeneratePassword:      in.autoGeneratePassword,
					PubliclyAccessible:        ptr.To(in.publiclyAccessible),
					ApplyImmediately:          ptr.To(true),
					SkipFinalSnapshot:         ptr.To(true),
					DBSubnetGroupNameSelector: &rdsv1beta1.InstanceSpecForProviderDBSubnetGroupNameSelector{MatchControllerRef: ptr.To(true)},
					PasswordSecretRef: &rdsv1beta1.InstanceSpecForProviderPasswordSecretRef{
						Name: ptr.To(in.passwordSecretName),
						Key:  ptr.To(in.passwordSecretKey),
					},
					VpcSecurityGroupIDSelector: &rdsv1beta1.InstanceSpecForProviderVpcSecurityGroupIDSelector{MatchLabels: in.networkLabels()},
				},
				// The provider publishes the connection details here. The password in
				// the connection Secret comes from them.
				WriteConnectionSecretToRef: &rdsv1beta1.InstanceSpecWriteConnectionSecretToRef{
					Name: ptr.To(in.name + "-rds-conn"),
				},
			},
		},
	})
	return built{resources: resources}, err
}
