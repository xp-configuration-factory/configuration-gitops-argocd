package main

import (
	"encoding/json"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
)

// A component builds the resources of one part of the installation. It depends
// only on the input, never on another component or on the order they run in.
type component interface {
	// Validate checks the parameters only this component cares about. Every
	// component's runs before anything is built.
	Validate(in *input) error
	Build(in *input) (built, error)
}

// noValidate is embedded by a component that has nothing to validate.
type noValidate struct{}

func (noValidate) Validate(*input) error { return nil }

// built is what a component contributes.
type built struct {
	resources map[resource.Name]*resource.DesiredComposed
	edges     []usageEdge
	messages  []string // what a resource that isn't composed yet waits for
}

// A usageEdge asks for By to be deleted before Of.
type usageEdge struct{ Of, By resource.Name }

// A decorator applies a rule to the whole desired set, once every component
// has built its resources.
type decorator func(in *input, desired map[resource.Name]*resource.DesiredComposed, edges []usageEdge) error

func defaultComponents() []component {
	return []component{
		release{},
		applicationSet{},
	}
}

// defaultDecorators is empty: no rule spans the two resources.
func defaultDecorators() []decorator { return nil }

// output is the result of a run: the composed resources, the XR's status by
// field path, and messages for the user.
type output struct {
	resources map[resource.Name]*resource.DesiredComposed
	status    map[string]any
	messages  []string
}

func compose(in *input, components []component, decorators []decorator) (*output, error) {
	var invalid []error
	for _, c := range components {
		invalid = append(invalid, c.Validate(in))
	}
	if err := errors.Join(invalid...); err != nil {
		return nil, err
	}

	out := &output{resources: map[resource.Name]*resource.DesiredComposed{}}
	var edges []usageEdge
	for _, c := range components {
		b, err := c.Build(in)
		if err != nil {
			return nil, err
		}
		for name, r := range b.resources {
			if _, ok := out.resources[name]; ok {
				return nil, errors.Errorf("more than one component builds the resource %s", name)
			}
			out.resources[name] = r
		}
		edges = append(edges, b.edges...)
		out.messages = append(out.messages, b.messages...)
	}
	for _, d := range decorators {
		if err := d(in, out.resources, edges); err != nil {
			return nil, err
		}
	}
	out.status = statusOf(in)
	return out, nil
}

// toComposedResources converts models by composition resource name. The
// generated models are not runtime.Objects, so composed.From does not accept
// them: they go through JSON instead.
func toComposedResources(models map[resource.Name]any) (map[resource.Name]*resource.DesiredComposed, error) {
	out := make(map[resource.Name]*resource.DesiredComposed, len(models))
	for name, model := range models {
		c := composed.New()
		if err := convertViaJSON(c, model); err != nil {
			return nil, errors.Wrapf(err, "cannot convert %s", name)
		}
		out[name] = &resource.DesiredComposed{Resource: c}
	}
	return out, nil
}

func convertViaJSON(to, from any) error {
	bs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(bs, to)
}
