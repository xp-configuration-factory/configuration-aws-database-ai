package main

import (
	"strconv"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metacorev1 "dev.upbound.io/models/io/k8s/core/meta/v1"
	corev1 "dev.upbound.io/models/io/k8s/core/v1"
)

// connectionSecret is the Secret with what a workload needs to connect. Its
// name, "<SQLInstance name>-connection", and its keys are part of this
// configuration's interface. It exists from the start, without data until the
// instance is observed.
type connectionSecret struct{ noValidate }

func (connectionSecret) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyConnectionSecret: &corev1.Secret{
			APIVersion: ptr.To(corev1.SecretAPIVersionV1),
			Kind:       ptr.To(corev1.SecretKindSecret),
			Metadata: &metacorev1.ObjectMeta{
				Name:      ptr.To(in.name + "-connection"),
				Namespace: ptr.To(in.namespace),
				Labels:    &map[string]string{"crossplane.io/composite": in.name},
			},
			Type: ptr.To("connection.crossplane.io/v1alpha1"),
			Data: ptr.To(in.connection.secretData()),
		},
	})
	if err != nil {
		return built{}, err
	}
	// Ready whatever it holds: what is still missing holds back the instance.
	resources[keyConnectionSecret].Ready = resource.ReadyTrue
	return built{resources: resources}, nil
}

// secretData is the data of the Secret. The values are plain here: converting
// the model to JSON encodes them.
func (c *connection) secretData() map[string][]byte {
	if c == nil {
		return map[string][]byte{}
	}
	port := c.port
	if port == 0 {
		port = 3306
	}
	return map[string][]byte{
		"endpoint": []byte(c.endpoint),
		"host":     []byte(c.host),
		"port":     []byte(strconv.FormatInt(port, 10)),
		"username": []byte(c.username),
		"password": []byte(c.password),
	}
}
