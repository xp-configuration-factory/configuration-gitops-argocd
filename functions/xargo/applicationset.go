package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
)

// applicationSet creates one Argo CD Application for each entry of key.components
// in the files of the Git repository. Its CRD comes with the Helm release. Until
// that is installed, the provider fails to create the ApplicationSet and retries.
type applicationSet struct{}

func (applicationSet) Validate(in *input) error {
	missing := ""
	switch {
	case in.source == nil:
		missing = "source"
	case in.source.Git == nil:
		missing = "source.git"
	case in.source.Git.Ref == nil:
		missing = "source.git.ref"
	default:
		return nil
	}
	return errors.Errorf("required but not set: spec.parameters.%s", missing)
}

func (applicationSet) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyApplicationSet: &kubernetesv1alpha1.Object{
			APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
			Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
			Spec: &kubernetesv1alpha1.ObjectSpec{
				ManagementPolicies: policies[kubernetesv1alpha1.ObjectSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[kubernetesv1alpha1.ObjectSpecProviderConfigRef](in.parameters),
				ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
					Manifest: ptr.To(applicationSetManifest(in.parameters)),
				},
				Watch: ptr.To(false),
			},
		},
	})
	return built{resources: resources}, err
}

// applicationSetManifest is the ApplicationSet in the target cluster. The strings
// in braces are templates that Argo CD fills in.
func applicationSetManifest(p *parameters) map[string]any {
	return map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "ApplicationSet",
		"metadata": map[string]any{
			"name":      p.providerConfigName,
			"namespace": argoNamespace,
		},
		"spec": map[string]any{
			"generators": []any{
				map[string]any{"matrix": map[string]any{"generators": []any{
					map[string]any{"git": gitGenerator(p.source.Git)},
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

// gitGenerator reads the files that list the Applications. Without a ref.name it
// reads them at HEAD, the default branch, because an ApplicationSet needs a
// revision. A URL that the XR doesn't set is left out.
func gitGenerator(git *gitopsv1alpha1.ArgoSpecParametersSourceGit) map[string]any {
	path := ptr.Deref(git.Path, "")
	if path == "" {
		path = "/"
	}
	revision := ptr.Deref(git.Ref.Name, "")
	if revision == "" {
		revision = "HEAD"
	}
	generator := map[string]any{
		"files":    []any{map[string]any{"path": path}},
		"revision": revision,
	}
	if git.URL != nil {
		generator["repoURL"] = *git.URL
	}
	return generator
}
