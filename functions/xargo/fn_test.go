package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

func mustResource(t *testing.T, v any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

func xr(t *testing.T, spec map[string]any) *fnv1.Resource {
	t.Helper()
	return mustResource(t, map[string]any{
		"apiVersion": "gitops.platform.upbound.io/v1alpha1",
		"kind":       "Argo",
		"metadata":   map[string]any{"name": "argo", "namespace": "team-a"},
		"spec":       spec,
	})
}

// required are the parameters the function needs. The XRD's defaults aren't
// there: no composition test renders an XR without them.
func required() map[string]any {
	return map[string]any{
		"providerConfigName": "cluster-a",
		"source": map[string]any{"git": map[string]any{
			"url": "https://git.example.com/team-a/apps.git",
			"ref": map[string]any{"name": "main"},
		}},
	}
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// The composition tests compare the chart values and the ApplicationSet in full.
// Here is what surrounds them, and what an XR without the XRD's defaults or with
// empty parameters changes.
func TestResources(t *testing.T) {
	type want struct {
		policies     any // nil: not set
		version      string
		redisHA      bool
		cmKeys       []string // besides the three that are always there
		url          any      // server.url, nil: not set
		gitGenerator map[string]any
	}
	git := func(set map[string]any) map[string]any {
		g := map[string]any{
			"repoURL":  "https://git.example.com/team-a/apps.git",
			"revision": "main",
			"files":    []any{map[string]any{"path": "/"}},
		}
		maps.Copy(g, set)
		return g
	}
	cases := map[string]struct {
		parameters map[string]any
		want       want
	}{
		"OnlyRequired": {
			want: want{version: "7.1.1", redisHA: true, gitGenerator: git(nil)},
		},
		"EverythingSet": {
			parameters: map[string]any{
				"managementPolicies": []any{"Observe", "Create"},
				"operators":          map[string]any{"argocd": map[string]any{"version": "7.3.11"}},
				"highAvailability":   false,
				"ingressUrl":         "argocd.example.com",
				"oidcConfig":         "issuer: https://login.example.com\n",
				"resourceInclusions": "- kinds: [Job]\n",
				"resourceExclusions": "- kinds: [Event]\n",
				"source": map[string]any{"git": map[string]any{
					"url":  "https://git.example.com/team-b/apps.git",
					"path": "clusters",
					"ref":  map[string]any{"name": "v1"},
				}},
			},
			want: want{
				policies: []any{"Observe", "Create"},
				version:  "7.3.11",
				cmKeys:   []string{"oidc.config", "resource.exclusions", "resource.inclusions", "url"},
				url:      "argocd.example.com",
				gitGenerator: map[string]any{
					"repoURL":  "https://git.example.com/team-b/apps.git",
					"revision": "v1",
					"files":    []any{map[string]any{"path": "clusters"}},
				},
			},
		},
		"EmptyCountsAsNotSet": {
			parameters: map[string]any{
				"operators":          map[string]any{"argocd": map[string]any{"version": ""}},
				"ingressUrl":         "",
				"oidcConfig":         "",
				"resourceInclusions": "",
				"resourceExclusions": "",
			},
			want: want{version: "7.1.1", redisHA: true, gitGenerator: git(nil)},
		},
		"EmptyObjectsAndLists": {
			parameters: map[string]any{
				"managementPolicies":  []any{},
				"operators":           map[string]any{"argocd": map[string]any{}},
				"kubeConfigSecretRef": map[string]any{},
				"source":              map[string]any{"git": map[string]any{"ref": map[string]any{}}},
			},
			want: want{
				policies:     []any{},
				version:      "7.1.1",
				redisHA:      true,
				gitGenerator: map[string]any{"revision": "HEAD", "files": []any{map[string]any{"path": "/"}}},
			},
		},
		"EmptyOperators": {
			parameters: map[string]any{"operators": map[string]any{}},
			want:       want{version: "7.1.1", redisHA: true, gitGenerator: git(nil)},
		},
		// Of the Git source, an empty path and an empty ref.name are replaced.
		"EmptyGitSource": {
			parameters: map[string]any{"source": map[string]any{"git": map[string]any{
				"url": "", "path": "", "ref": map[string]any{"name": ""},
			}}},
			want: want{version: "7.1.1", redisHA: true, gitGenerator: git(map[string]any{"repoURL": "", "revision": "HEAD"})},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			parameters := required()
			maps.Copy(parameters, tc.parameters)
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, map[string]any{"parameters": parameters})}})
			if r := rsp.GetResults(); len(r) != 0 {
				t.Fatalf("results: want none, got %v", r)
			}
			got := map[string]map[string]any{}
			for n, r := range rsp.GetDesired().GetResources() {
				got[n] = r.GetResource().AsMap()
				if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
					t.Errorf("%s: readiness is set, want it left to a later step", n)
				}
			}
			if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, []string{"argoApplicationSet", "releaseArgo"}) {
				t.Fatalf("composed resources: got %v", names)
			}

			// The values and the manifest are checked on their own.
			releaseForProvider := got["releaseArgo"]["spec"].(map[string]any)["forProvider"].(map[string]any)
			values := releaseForProvider["values"].(map[string]any)
			delete(releaseForProvider, "values")
			objectForProvider := got["argoApplicationSet"]["spec"].(map[string]any)["forProvider"].(map[string]any)
			manifest := objectForProvider["manifest"].(map[string]any)
			delete(objectForProvider, "manifest")

			wantResources := map[string]map[string]any{
				"releaseArgo": {
					"apiVersion": "helm.m.crossplane.io/v1beta1",
					"kind":       "Release",
					"metadata":   map[string]any{"annotations": map[string]any{"crossplane.io/external-name": "argocd"}},
					"spec": map[string]any{
						"providerConfigRef": map[string]any{"kind": "ProviderConfig", "name": "cluster-a"},
						"forProvider": map[string]any{
							"namespace": "argocd",
							"chart": map[string]any{
								"name":       "argo-cd",
								"repository": "https://argoproj.github.io/argo-helm",
								"version":    tc.want.version,
							},
						},
					},
				},
				"argoApplicationSet": {
					"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
					"kind":       "Object",
					"spec": map[string]any{
						"providerConfigRef": map[string]any{"kind": "ProviderConfig", "name": "cluster-a"},
						"forProvider":       map[string]any{},
						"watch":             false,
					},
				},
			}
			if tc.want.policies != nil {
				for _, r := range wantResources {
					r["spec"].(map[string]any)["managementPolicies"] = tc.want.policies
				}
			}
			if diff := cmp.Diff(wantResources, got); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}

			cmKeys := append([]string{"application.resourceTrackingMethod", "resource.customizations", "resource.respectRBAC"}, tc.want.cmKeys...)
			slices.Sort(cmKeys)
			if diff := cmp.Diff(cmKeys, slices.Sorted(maps.Keys(values["configs"].(map[string]any)["cm"].(map[string]any)))); diff != "" {
				t.Errorf("keys of configs.cm (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want.url, values["server"].(map[string]any)["url"]); diff != "" {
				t.Errorf("server.url (-want +got):\n%s", diff)
			}
			if _, ok := values["global"]; ok != (tc.want.url != nil) {
				t.Errorf("global: set is %t, want it exactly when server.url is", ok)
			}
			if diff := cmp.Diff(map[string]any{"enabled": tc.want.redisHA}, values["redis-ha"]); diff != "" {
				t.Errorf("redis-ha (-want +got):\n%s", diff)
			}

			generator := manifest["spec"].(map[string]any)["generators"].([]any)[0].(map[string]any)["matrix"].(map[string]any)["generators"].([]any)[0]
			if diff := cmp.Diff(map[string]any{"git": tc.want.gitGenerator}, generator); diff != "" {
				t.Errorf("git generator (-want +got):\n%s", diff)
			}
		})
	}
}

// Nothing is composed from an incomplete XR, and what earlier steps desire
// stays as it was.
func TestMissingParameters(t *testing.T) {
	with := func(name string, value any) map[string]any {
		p := required()
		if value == nil {
			delete(p, name)
		} else {
			p[name] = value
		}
		return map[string]any{"parameters": p}
	}
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"Parameters":         {map[string]any{}, "spec.parameters"},
		"ProviderConfigName": {with("providerConfigName", nil), "spec.parameters.providerConfigName"},
		"Source":             {with("source", nil), "spec.parameters.source"},
		"Git":                {with("source", map[string]any{}), "spec.parameters.source.git"},
		"GitRef": {
			with("source", map[string]any{"git": map[string]any{"url": "https://git.example.com/team-a/apps.git"}}),
			"spec.parameters.source.git.ref",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			earlier := &fnv1.State{Resources: map[string]*fnv1.Resource{
				"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
			}}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec)}, Desired: earlier})
			if diff := cmp.Diff([]string{"required but not set: " + tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
				t.Errorf("desired state (-want +got):\n%s", diff)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	status := map[string]any{"earlier": "kept"}
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: xr(t, map[string]any{"parameters": required()})},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": status}),
			Resources: map[string]*fnv1.Resource{"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})},
		},
	})
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	names := slices.Sorted(maps.Keys(rsp.GetDesired().GetResources()))
	if diff := cmp.Diff([]string{"argoApplicationSet", "earlier", "releaseArgo"}, names); diff != "" {
		t.Errorf("desired resources (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(status, rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	_, err := compose(&input{parameters: &parameters{}}, []component{release{}, release{}}, nil)
	want := "more than one component builds the resource releaseArgo"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
