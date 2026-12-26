package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// release installs Argo CD with its Helm chart.
type release struct{ noValidate }

func (release) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyRelease: &helmv1beta1.Release{
			APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
			Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
			Metadata: &metav1.ObjectMeta{
				// The name of the Helm release. Another one installs a second Argo CD.
				Annotations: &map[string]string{"crossplane.io/external-name": "argocd"},
			},
			Spec: &helmv1beta1.ReleaseSpec{
				ManagementPolicies: policies[helmv1beta1.ReleaseSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[helmv1beta1.ReleaseSpecProviderConfigRef](in.parameters),
				ForProvider: &helmv1beta1.ReleaseSpecForProvider{
					Chart: &helmv1beta1.ReleaseSpecForProviderChart{
						Name:       ptr.To("argo-cd"),
						Repository: ptr.To("https://argoproj.github.io/argo-helm"),
						Version:    ptr.To(in.chartVersion),
					},
					Namespace: ptr.To(argoNamespace),
					Values:    ptr.To(chartValues(in.parameters)),
				},
			},
		},
	})
	return built{resources: resources}, err
}
