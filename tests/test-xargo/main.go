// Package main generates the composition tests for Argo: the examples, and the inputs that no example has.
package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
)

func main() {
	tests := examples()
	for _, c := range cases() {
		tests = append(tests, c.test())
	}

	// Wrap in items array as expected by the test runner
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// examples are the tests of the examples.
func examples() []metav1alpha1.CompositionTest {
	const name = "configuration-gitops-argocd"
	git := map[string]any{
		"repoURL":  "https://github.com/upbound/configuration-gitops-argocd.git",
		"revision": "HEAD",
		"files":    []any{map[string]any{"path": "gitops"}},
	}

	example := compositionTest("test-xargo",
		exampleXR(name),
		composesTwoResources(name),
		release(name, []string{"*"}, "7.1.1", defaultChartValues()),
		applicationSet(name, []string{"*"}, git),
	)
	example.Spec.XrPath = ptr.To("examples/argocd-xr.yaml")

	withOIDC := compositionTest("test-xargo-withoidc",
		composesTwoResources(name),
		release(name, []string{"*"}, "7.1.1", merge(defaultChartValues(), map[string]any{
			"configs": map[string]any{"cm": map[string]any{
				"url": "https://configuration-gitops-argocd.example.com",
				"oidc.config": `name: Keycloak
issuer: https://configuration-gitops-argocd.example.com/realms/master
clientID: argocd
clientSecret: 0000000000000000000
requestedScopes: ['openid', 'profile', 'email', 'groups']
`,
				"resource.inclusions": `- apiGroups:
  - "*"
  kinds:
  - Provider
  - Function
  - Configuration
  - CompositeResourceDefinition
  - Composition
  clusters:
  - "ctp-*"
`,
				"resource.exclusions": `- kinds:
  - ProviderConfigUsage
  apiGroups:
  - "*"
- kinds:
  - "Nodes"
  apiGroups:
  - "*"
  clusters:
  - "ctp-*"
`,
			}},
			"server": map[string]any{"url": "configuration-gitops-argocd.example.com"},
			"global": map[string]any{"domain": "configuration-gitops-argocd.example.com"},
		})),
		applicationSet(name, []string{"*"}, git),
	)
	withOIDC.Spec.XrPath = ptr.To("examples/argocd-withoidc-xr.yaml")

	return []metav1alpha1.CompositionTest{example, withOIDC}
}

// exampleXR is examples/argocd-xr.yaml with the defaults of the API.
func exampleXR(name string) gitopsv1alpha1.Argo {
	return gitopsv1alpha1.Argo{
		APIVersion: ptr.To(gitopsv1alpha1.ArgoAPIVersiongitopsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gitopsv1alpha1.ArgoKindArgo),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To("default")},
		Spec: &gitopsv1alpha1.ArgoSpec{
			Parameters: &gitopsv1alpha1.ArgoSpecParameters{
				ProviderConfigName: ptr.To(name),
				ManagementPolicies: &[]gitopsv1alpha1.ArgoSpecParametersManagementPoliciesItem{"*"},
				HighAvailability:   ptr.To(true),
				Operators: &gitopsv1alpha1.ArgoSpecParametersOperators{
					Argocd: &gitopsv1alpha1.ArgoSpecParametersOperatorsArgocd{Version: ptr.To("7.1.1")},
				},
				Source: &gitopsv1alpha1.ArgoSpecParametersSource{
					Git: &gitopsv1alpha1.ArgoSpecParametersSourceGit{
						URL:  ptr.To("https://github.com/upbound/configuration-gitops-argocd.git"),
						Path: ptr.To("gitops"),
						Ref:  &gitopsv1alpha1.ArgoSpecParametersSourceGitRef{Name: ptr.To("HEAD")},
					},
				},
			},
		},
	}
}

// A testCase is an Argo that sets the required parameters and those in parameters, and what it renders. A field of the
// expectation that a case leaves out has the value that an Argo with the required parameters alone renders.
type testCase struct {
	name   string
	xrName string
	// parameters replace the required ones as a whole, so that a case can leave one out of source.git.
	parameters map[string]any

	providerConfigName string
	managementPolicies []string // nil for the default, empty for no policy
	version            string
	chartValues        map[string]any // merged into the default ones
	git                map[string]any
}

func requiredParameters() map[string]any {
	return map[string]any{
		"providerConfigName": "team-a",
		"source": map[string]any{"git": map[string]any{
			"url":  "https://git.example.com/team-a/apps.git",
			"path": "clusters",
			"ref":  map[string]any{"name": "main"},
		}},
	}
}

func (c testCase) test() metav1alpha1.CompositionTest {
	xrName := orDefault(c.xrName, "argo")
	providerConfigName := orDefault(c.providerConfigName, "team-a")
	version := orDefault(c.version, "7.1.1")
	policies := c.managementPolicies
	if policies == nil {
		policies = []string{"*"}
	}
	git := c.git
	if git == nil {
		git = map[string]any{
			"repoURL":  "https://git.example.com/team-a/apps.git",
			"revision": "main",
			"files":    []any{map[string]any{"path": "clusters"}},
		}
	}
	parameters := requiredParameters()
	maps.Copy(parameters, c.parameters)

	test := compositionTest("test-xargo-"+c.name,
		composesTwoResources(xrName),
		release(providerConfigName, policies, version, merge(defaultChartValues(), c.chartValues)),
		applicationSet(providerConfigName, policies, git),
	)
	test.Spec.Xr = &metav1alpha1.CompositionTestSpecXr{
		"apiVersion": "gitops.platform.upbound.io/v1alpha1",
		"kind":       "Argo",
		"metadata":   map[string]any{"name": xrName, "namespace": "default"},
		"spec":       map[string]any{"parameters": parameters},
	}
	return test
}

func cases() []testCase {
	const oidcWithSecretReference = "issuer: https://login.team-a.example.com\nclientID: team-a\nclientSecret: $team-a-oidc:clientSecret\n"

	return []testCase{
		{
			name:   "every-parameter",
			xrName: "argo-of-team-b",
			parameters: map[string]any{
				"providerConfigName": "team-b-cluster",
				"managementPolicies": []any{"Create", "Observe", "Update", "LateInitialize"},
				"highAvailability":   false,
				"operators":          map[string]any{"argocd": map[string]any{"version": "7.3.11"}},
				"source": map[string]any{"git": map[string]any{
					"url":  "https://git.example.com/team-b/platform.git",
					"path": "environments/production",
					"ref":  map[string]any{"name": "v1.2.3"},
				}},
			},
			providerConfigName: "team-b-cluster",
			managementPolicies: []string{"Create", "Observe", "Update", "LateInitialize"},
			version:            "7.3.11",
			chartValues:        map[string]any{"redis-ha": map[string]any{"enabled": false}},
			git: map[string]any{
				"repoURL":  "https://git.example.com/team-b/platform.git",
				"revision": "v1.2.3",
				"files":    []any{map[string]any{"path": "environments/production"}},
			},
		},
		// An empty string counts as not set, for each of the four on its own.
		{
			name: "empty-exclusions",
			parameters: map[string]any{
				"ingressUrl":         "argocd.team-a.example.com",
				"resourceInclusions": "- kinds: [Deployment]\n",
				"resourceExclusions": "",
			},
			chartValues: map[string]any{
				"configs": map[string]any{"cm": map[string]any{
					"url":                 "https://argocd.team-a.example.com",
					"resource.inclusions": "- kinds: [Deployment]\n",
				}},
				"server": map[string]any{"url": "argocd.team-a.example.com"},
				"global": map[string]any{"domain": "argocd.team-a.example.com"},
			},
		},
		{
			name: "empty-ingress-url-and-inclusions",
			parameters: map[string]any{
				"ingressUrl":         "",
				"resourceInclusions": "",
				"resourceExclusions": "- kinds: [Event]\n",
			},
			chartValues: map[string]any{
				"configs": map[string]any{"cm": map[string]any{"resource.exclusions": "- kinds: [Event]\n"}},
			},
		},
		{
			name: "empty-oidc-config",
			parameters: map[string]any{
				"oidcConfig":         "",
				"resourceInclusions": "- kinds: [Job]\n",
			},
			chartValues: map[string]any{
				"configs": map[string]any{"cm": map[string]any{"resource.inclusions": "- kinds: [Job]\n"}},
			},
		},
		// A reference to a key of a Secret reaches Argo CD as written.
		{
			name:       "oidc-config-with-secret-reference",
			parameters: map[string]any{"oidcConfig": oidcWithSecretReference},
			chartValues: map[string]any{
				"configs": map[string]any{"cm": map[string]any{"oidc.config": oidcWithSecretReference}},
			},
		},
		{
			name: "no-path-ref-name-or-version",
			parameters: map[string]any{
				"operators": map[string]any{},
				"source": map[string]any{"git": map[string]any{
					"url": "https://git.example.com/team-a/apps.git",
					"ref": map[string]any{},
				}},
			},
			git: map[string]any{
				"repoURL":  "https://git.example.com/team-a/apps.git",
				"revision": "HEAD",
				"files":    []any{map[string]any{"path": "/"}},
			},
		},
		{
			name: "empty-ref-name",
			parameters: map[string]any{
				"source": map[string]any{"git": map[string]any{
					"url":  "https://git.example.com/team-a/apps.git",
					"path": "clusters",
					"ref":  map[string]any{"name": ""},
				}},
			},
			git: map[string]any{
				"repoURL":  "https://git.example.com/team-a/apps.git",
				"revision": "HEAD",
				"files":    []any{map[string]any{"path": "clusters"}},
			},
		},
		{
			name: "empty-path",
			parameters: map[string]any{
				"source": map[string]any{"git": map[string]any{
					"url":  "https://git.example.com/team-a/apps.git",
					"path": "",
					"ref":  map[string]any{"name": "main"},
				}},
			},
			git: map[string]any{
				"repoURL":  "https://git.example.com/team-a/apps.git",
				"revision": "main",
				"files":    []any{map[string]any{"path": "/"}},
			},
		},
		// A list that isn't longer than the default replaces it, and doesn't merge with it.
		{
			name:               "observe-only",
			parameters:         map[string]any{"managementPolicies": []any{"Observe"}},
			managementPolicies: []string{"Observe"},
		},
		// No policy at all pauses both resources.
		{
			name:               "no-management-policy",
			parameters:         map[string]any{"managementPolicies": []any{}},
			managementPolicies: []string{},
		},
		// Nothing reads the kubeconfig Secret.
		{
			name: "kubeconfig-secret",
			parameters: map[string]any{
				"kubeConfigSecretRef": map[string]any{"name": "team-a-kubeconfig", "key": "config"},
			},
		},
	}
}

// compositionTest is a test without its XR: the caller sets XrPath or Xr.
func compositionTest(name string, assertions ...any) metav1alpha1.CompositionTest {
	assertResources := resourcesToItems[metav1alpha1.CompositionTestSpecAssertResourcesItem](assertions...)
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources: &assertResources,
			CompositionPath: ptr.To("apis/composition.yaml"),
			XrdPath:         ptr.To("apis/definition.yaml"),
			TimeoutSeconds:  ptr.To(60),
			Validate:        ptr.To(false),
		},
	}
}

func orDefault(value, def string) string {
	if value == "" {
		return def
	}
	return value
}

func toItem[T any](resource any) T {
	var item T
	if err := convertViaJSON(&item, resource); err != nil {
		panic(fmt.Sprintf("converting item: %v", err))
	}
	return item
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, res := range resources {
		items = append(items, toItem[T](res))
	}
	return items
}

func convertViaJSON(to, from any) error {
	bs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(bs, to)
}
