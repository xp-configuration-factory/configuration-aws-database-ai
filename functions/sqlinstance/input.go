package main

import (
	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	*parameters

	name      string // the XR's
	namespace string // the XR's

	// connection is nil until the instance is observed.
	connection *connection
}

// connection is what the observed instance says about how to connect to it. A
// field it doesn't have yet is empty.
type connection struct {
	endpoint string
	host     string
	port     int64
	username string
	password string
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	// Only the parameters are converted to the model: nothing in the XR's status
	// can keep the function from running.
	var spec platformawsv1alpha1.SQLInstanceSpecParameters
	if err := oxr.Resource.GetValueInto("spec.parameters", &spec); err != nil {
		return nil, errors.Wrap(err, "cannot read the parameters")
	}
	p, err := parseParameters(&spec)
	if err != nil {
		return nil, err
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}
	in := &input{parameters: p, name: oxr.Resource.GetName(), namespace: oxr.Resource.GetNamespace()}
	if i, ok := observed[keyInstance]; ok {
		in.connection = connectionOf(i)
	}
	return in, nil
}

func connectionOf(instance resource.ObservedComposed) *connection {
	// An error means that the field isn't there yet: it stays empty.
	endpoint, _ := instance.Resource.GetString("status.atProvider.endpoint")
	host, _ := instance.Resource.GetString("status.atProvider.address")
	port, _ := instance.Resource.GetInteger("status.atProvider.port")
	username, _ := instance.Resource.GetString("spec.forProvider.username")
	return &connection{
		endpoint: endpoint,
		host:     host,
		port:     port,
		username: username,
		password: string(instance.ConnectionDetails["password"]),
	}
}
