package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
)

// defaultChartVersion is for an XR with an empty operators or operators.argocd.
// It is the default of the XRD, and the two change together.
const defaultChartVersion = "7.1.1"

// parameters are the XR's spec.parameters, defaulted. An empty string is a
// parameter that isn't set.
type parameters struct {
	providerConfigName string // also the name of the ApplicationSet
	managementPolicies *[]gitopsv1alpha1.ArgoSpecParametersManagementPoliciesItem

	chartVersion       string
	highAvailability   bool
	ingressURL         string
	oidcConfig         string
	resourceInclusions string
	resourceExclusions string

	source *gitopsv1alpha1.ArgoSpecParametersSource
}

func parseParameters(xr *gitopsv1alpha1.Argo) (*parameters, error) {
	if xr.Spec == nil || xr.Spec.Parameters == nil {
		return nil, errors.New("required but not set: spec.parameters")
	}
	in := xr.Spec.Parameters
	if in.ProviderConfigName == nil {
		return nil, errors.New("required but not set: spec.parameters.providerConfigName")
	}
	p := &parameters{
		providerConfigName: *in.ProviderConfigName,
		managementPolicies: in.ManagementPolicies,
		chartVersion:       defaultChartVersion,
		highAvailability:   ptr.Deref(in.HighAvailability, true),
		ingressURL:         ptr.Deref(in.IngressURL, ""),
		oidcConfig:         ptr.Deref(in.OidcConfig, ""),
		resourceInclusions: ptr.Deref(in.ResourceInclusions, ""),
		resourceExclusions: ptr.Deref(in.ResourceExclusions, ""),
		source:             in.Source,
	}
	if o := in.Operators; o != nil && o.Argocd != nil && ptr.Deref(o.Argocd.Version, "") != "" {
		p.chartVersion = *o.Argocd.Version
	}
	return p, nil
}

// policies converts the management policies to a model's enum type. An empty list
// stays one, because it pauses the resource. A missing one is left out.
func policies[T ~string](p *parameters) *[]T {
	if p.managementPolicies == nil {
		return nil
	}
	out := make([]T, len(*p.managementPolicies))
	for i, m := range *p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}

// providerConfigRef refers to the ProviderConfig in the XR's namespace, in the
// type of the model it is used in.
func providerConfigRef[T ~struct {
	Kind *string `json:"kind,omitempty"`
	Name *string `json:"name,omitempty"`
}](p *parameters) *T {
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(p.providerConfigName)}
}
