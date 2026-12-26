package main

import (
	"maps"
	"slices"
	"strings"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// composesTwoResources expects the XR to compose the release and the ApplicationSet, and nothing else.
func composesTwoResources(xrName string) map[string]any {
	return map[string]any{
		"apiVersion": "gitops.platform.upbound.io/v1alpha1",
		"kind":       "Argo",
		"metadata":   map[string]any{"name": xrName, "namespace": "default"},
		"spec":       map[string]any{"crossplane": map[string]any{"(length(resourceRefs))": 2}},
	}
}

// release is the expected Helm release of Argo CD.
func release(providerConfigName string, managementPolicies []string, version string, chartValues map[string]any) helmv1beta1.Release {
	return helmv1beta1.Release{
		APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
		Metadata: &metav1.ObjectMeta{
			Annotations: &map[string]string{
				"crossplane.io/composition-resource-name": "releaseArgo",
				"crossplane.io/external-name":             "argocd",
			},
		},
		Spec: &helmv1beta1.ReleaseSpec{
			ManagementPolicies: policies[helmv1beta1.ReleaseSpecManagementPoliciesItem](managementPolicies),
			ProviderConfigRef: &helmv1beta1.ReleaseSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(providerConfigName),
			},
			ForProvider: &helmv1beta1.ReleaseSpecForProvider{
				Namespace: ptr.To("argocd"),
				Chart: &helmv1beta1.ReleaseSpecForProviderChart{
					Name:       ptr.To("argo-cd"),
					Repository: ptr.To("https://argoproj.github.io/argo-helm"),
					Version:    ptr.To(version),
				},
				Values: ptr.To(exact(chartValues).(map[string]any)),
			},
		},
	}
}

// applicationSet is the expected Object with the ApplicationSet, which has the name of the ProviderConfig. git is its
// Git generator.
func applicationSet(providerConfigName string, managementPolicies []string, git map[string]any) map[string]any {
	object := toItem[map[string]any](kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: policies[kubernetesv1alpha1.ObjectSpecManagementPoliciesItem](managementPolicies),
			ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(providerConfigName),
			},
			ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
				Manifest: ptr.To(exact(applicationSetManifest(providerConfigName, git)).(map[string]any)),
			},
			Watch: ptr.To(false),
		},
	})
	// The model of the metadata has no room for the check that the Object has no external name.
	object["metadata"] = map[string]any{
		"annotations": map[string]any{"crossplane.io/composition-resource-name": "argoApplicationSet"},
		`(annotations."crossplane.io/external-name" == null)`: true,
	}
	return object
}

func applicationSetManifest(name string, git map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "ApplicationSet",
		"metadata":   map[string]any{"name": name, "namespace": "argocd"},
		"spec": map[string]any{
			"generators": []any{
				map[string]any{"matrix": map[string]any{"generators": []any{
					map[string]any{"git": git},
					map[string]any{"list": map[string]any{
						"elements":     []any{},
						"elementsYaml": "{{ .key.components | toJson }}",
					}},
				}}},
			},
			"goTemplate":        true,
			"goTemplateOptions": []any{"missingkey=error"},
			"template": map[string]any{
				"metadata": map[string]any{"name": "{{.name}}"},
				"spec": map[string]any{
					"destination": map[string]any{
						"namespace": "{{.namespace}}",
						"server":    "{{.server}}",
					},
					"project": "{{.project}}",
					"source": map[string]any{
						"repoURL":        "{{.repoUrl}}",
						"targetRevision": "{{.version}}",
						"path":           "{{.folder}}",
					},
					"syncPolicy": map[string]any{
						"automated":   map[string]any{"selfHeal": true},
						"syncOptions": []any{"CreateNamespace=true"},
					},
				},
			},
		},
	}
}

func policies[T ~string](names []string) *[]T {
	items := make([]T, 0, len(names))
	for _, name := range names {
		items = append(items, T(name))
	}
	return &items
}

// exact adds the names of the keys to every map of an expected value, so that a surplus key fails too: an assertion
// passes when the render has more keys than it names.
func exact(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v)+1)
		for key, item := range v {
			out[key] = exact(item)
		}
		out["(join(', ', sort(keys(@))))"] = strings.Join(slices.Sorted(maps.Keys(v)), ", ")
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			out = append(out, exact(item))
		}
		return out
	default:
		return value
	}
}

// merge sets the values of changes in base, map by map.
func merge(base, changes map[string]any) map[string]any {
	for key, change := range changes {
		current, ok := base[key].(map[string]any)
		nested, isMap := change.(map[string]any)
		if ok && isMap {
			change = merge(current, nested)
		}
		base[key] = change
	}
	return base
}
