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
// configuration's interface. It exists from the start and gets each key once the
// observed instance has its value.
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

// secretData is the data of the Secret. It has a key only for what the instance
// has a value for: a container that refers to a missing key waits for it, while
// one that gets an empty value starts with it. The values are plain here:
// converting the model to JSON encodes them.
func (c *connection) secretData() map[string][]byte {
	data := map[string][]byte{}
	if c == nil {
		return data
	}
	values := map[string]string{
		"endpoint": c.endpoint,
		"host":     c.host,
		"username": c.username,
		"password": c.password,
	}
	if c.port != 0 {
		values["port"] = strconv.FormatInt(c.port, 10)
	}
	for key, value := range values {
		if value != "" {
			data[key] = []byte(value)
		}
	}
	return data
}
