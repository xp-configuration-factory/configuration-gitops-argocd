package main

import (
	"context"
	"maps"

	"google.golang.org/protobuf/proto"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/response"
)

// Function composes the Helm release that installs Argo CD and the ApplicationSet
// that creates its Applications.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction reads the request, composes the resources of an Argo XR and
// writes them to the response.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())
	rsp := response.To(req, response.DefaultTTL)

	in, err := newInput(req)
	if err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}
	out, err := compose(in, defaultComponents(), defaultDecorators())
	if err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}
	if err := write(rsp, req, out); err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}
	for _, m := range out.messages {
		response.Normal(rsp, m)
	}
	return rsp, nil
}

// write adds the composed resources and the status to what earlier pipeline
// steps desire. On an error the response's desired state stays as it was.
func write(rsp *fnv1.RunFunctionResponse, req *fnv1.RunFunctionRequest, out *output) error {
	desired, err := request.GetDesiredComposedResources(req)
	if err != nil {
		return errors.Wrap(err, "cannot get desired composed resources")
	}
	maps.Copy(desired, out.resources)

	dxr, err := request.GetDesiredCompositeResource(req)
	if err != nil {
		return errors.Wrap(err, "cannot get desired composite resource")
	}
	for path, value := range out.status {
		if err := dxr.Resource.SetValue(path, value); err != nil {
			return errors.Wrapf(err, "cannot set %s", path)
		}
	}

	next := &fnv1.RunFunctionResponse{Desired: &fnv1.State{}}
	if d := rsp.GetDesired(); d != nil {
		next.Desired = proto.Clone(d).(*fnv1.State)
	}
	if err := response.SetDesiredComposedResources(next, desired); err != nil {
		return errors.Wrap(err, "cannot set desired composed resources")
	}
	if err := response.SetDesiredCompositeResource(next, dxr); err != nil {
		return errors.Wrap(err, "cannot set desired composite resource")
	}
	rsp.Desired = next.GetDesired()
	return nil
}
