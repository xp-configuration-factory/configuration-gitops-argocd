// Package main generates the E2ETest for Argo: a network and an EKS cluster, then an Argo CD on it that syncs a fixture
// of this repository. The ProviderConfig it creates uses web identity (no credential value is in this program).
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	gitopsv1alpha1 "dev.upbound.io/models/io/upbound/platform/gitops/v1alpha1"
)

const (
	namespace = "default"
	region    = "us-west-1"
	// clusterID ties the cluster to its network. The EKS configuration names the cluster's ProviderConfigs after it.
	clusterID = "uptest-gitops-argocd-cluster"
)

func main() {
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](
		eks(),
		argo(),
		syncedConfigMap(),
	)
	// Installed before the test manifests, so Network and EKS exist when they apply.
	initResources := resourcesToItems[metav1alpha1.E2ETestSpecInitResourcesItem](
		noDefaultActivation(),
		pkg("Configuration", "configuration-aws-eks", "xpkg.upbound.io/upbound/configuration-aws-eks:v2.4.0"),
		pkg("Configuration", "configuration-aws-network", "xpkg.upbound.io/upbound/configuration-aws-network:v2.2.0"),
		// A dependency of both, listed so that its API and the permission for it
		// are there when the ProviderConfig is applied.
		pkg("Provider", "upbound-provider-family-aws", "xpkg.upbound.io/upbound/provider-family-aws:v2.11.0"),
	)
	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](
		providerConfig(),
		// Not a manifest: up deletes manifests all at once, and in-cluster
		// controllers (public subnets) lose the AWS APIs with the network's
		// routes before they delete their volumes and load balancers. The
		// workflow deletes extraResources after everything else.
		network(),
	)
	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata: &metav1.ObjectMeta{
			Name: ptr.To("argocd-e2e-test"),
		},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version: ptr.To("2.5.0-up.2"),
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone),
				},
			},
			DefaultConditions:   &[]string{"Ready"},
			Manifests:           &manifests,
			InitResources:       &initResources,
			ExtraResources:      &extraResources,
			SkipDelete:          ptr.To(false),
			SetupTimeoutSeconds: ptr.To(600),
			// EKS node group + cluster + VPC take ~12–15 min to delete; up's default
			// (600 s) tears the control plane down earlier and leaks them.
			CleanupTimeoutSeconds: ptr.To(2700),
			TimeoutSeconds:        ptr.To(4500),
		},
	}

	// Wrap in items array as expected by the test runner
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func eks() map[string]any {
	return map[string]any{
		"apiVersion": "aws.platform.upbound.io/v1alpha1",
		"kind":       "EKS",
		"metadata": map[string]any{
			"name":      "configuration-gitops-argocd-cluster",
			"namespace": namespace,
		},
		"spec": map[string]any{
			"parameters": map[string]any{
				"accessConfig": map[string]any{
					"authenticationMode":                      "API_AND_CONFIG_MAP",
					"bootstrapClusterCreatorAdminPermissions": true,
				},
				"id": clusterID,
				"nodes": map[string]any{
					"count": 1,
					// t3.small allows 11 pods per node. The EKS addons (kube-proxy,
					// vpc-cni, coredns x2, pod-identity-agent, ebs-csi x3) take 8, and
					// Argo CD needs 6 more. The addons have a higher priority: when they
					// start after Argo CD, they can preempt its pods, which then stay
					// Pending, and nothing is synced. t3.medium allows 17.
					"instanceType": "t3.medium",
				},
				"region":  region,
				"version": "1.33",
			},
		},
	}
}

func argo() gitopsv1alpha1.Argo {
	return gitopsv1alpha1.Argo{
		APIVersion: ptr.To(gitopsv1alpha1.ArgoAPIVersiongitopsPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(gitopsv1alpha1.ArgoKindArgo),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("test-argocd-instance"),
			Namespace: ptr.To(namespace),
		},
		Spec: &gitopsv1alpha1.ArgoSpec{
			Parameters: &gitopsv1alpha1.ArgoSpecParameters{
				ProviderConfigName: ptr.To(clusterID),
				ManagementPolicies: &[]gitopsv1alpha1.ArgoSpecParametersManagementPoliciesItem{"*"},
				// Single Redis: the test cluster has one node, and redis-ha
				// needs three (hard pod anti-affinity).
				HighAvailability: ptr.To(false),
				Operators: &gitopsv1alpha1.ArgoSpecParametersOperators{
					Argocd: &gitopsv1alpha1.ArgoSpecParametersOperatorsArgocd{
						Version: ptr.To("7.1.1"),
					},
				},
				Source: &gitopsv1alpha1.ArgoSpecParametersSource{
					Git: &gitopsv1alpha1.ArgoSpecParametersSourceGit{
						// The ApplicationSet's git files generator reads this
						// file; its one component deploys a ConfigMap (plain
						// Kubernetes objects: the EKS cluster has no Crossplane).
						URL:  ptr.To("https://github.com/upbound/configuration-gitops-argocd.git"),
						Path: ptr.To("tests/fixtures/argo-sync/components.yaml"),
						Ref:  &gitopsv1alpha1.ArgoSpecParametersSourceGitRef{Name: ptr.To("main")},
					},
				},
			},
		},
	}
}

// syncedConfigMap is Ready only once Argo CD has synced the fixture's ConfigMap into the
// EKS cluster, so the test proves Argo CD actually syncs.
func syncedConfigMap() kubernetesv1alpha1.Object {
	return kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata: &metav1.ObjectMeta{
			Name:      ptr.To("argo-e2e-sync-configmap"),
			Namespace: ptr.To(namespace),
		},
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: &[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{"Observe"},
			ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(clusterID),
			},
			ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
				Manifest: &map[string]any{
					"apiVersion": "v1",
					"kind":       "ConfigMap",
					"metadata": map[string]any{
						"name":      "argo-e2e-sync",
						"namespace": "argo-e2e-sync",
					},
				},
			},
		},
	}
}

// noDefaultActivation switches off the default policy, which activates every type: the Argo becomes Ready only if this
// package's own policy activates all it composes. The network and cluster packages ship theirs.
func noDefaultActivation() map[string]any {
	return map[string]any{
		"apiVersion": "apiextensions.crossplane.io/v1alpha1",
		"kind":       "ManagedResourceActivationPolicy",
		"metadata":   map[string]any{"name": "default"},
		"spec":       map[string]any{"activate": []string{""}},
	}
}

func pkg(kind, name, ref string) map[string]any {
	return map[string]any{
		"apiVersion": "pkg.crossplane.io/v1",
		"kind":       kind,
		"metadata":   map[string]any{"name": name},
		"spec":       map[string]any{"package": ref},
	}
}

func providerConfig() map[string]any {
	return map[string]any{
		"apiVersion": "aws.m.upbound.io/v1beta1",
		"kind":       "ProviderConfig",
		"metadata": map[string]any{
			"name":      "default",
			"namespace": namespace,
		},
		"spec": map[string]any{
			"credentials": map[string]any{
				"source": "Upbound",
				"upbound": map[string]any{
					"webIdentity": map[string]any{
						"roleARN": "arn:aws:iam::609897127049:role/solutions-e2e-provider-aws",
					},
				},
			},
		},
	}
}

func network() map[string]any {
	return map[string]any{
		"apiVersion": "aws.platform.upbound.io/v1alpha1",
		"kind":       "Network",
		"metadata": map[string]any{
			"name":      "configuration-gitops-argocd-network",
			"namespace": namespace,
		},
		"spec": map[string]any{
			"parameters": map[string]any{
				"id":           clusterID,
				"region":       region,
				"vpcCidrBlock": "192.168.0.0/16",
				"subnets": []any{
					subnet("us-west-1b", "public", "192.168.0.0/18"),
					subnet("us-west-1c", "public", "192.168.64.0/18"),
					subnet("us-west-1b", "private", "192.168.128.0/18"),
					subnet("us-west-1c", "private", "192.168.192.0/18"),
				},
			},
		},
	}
}

func subnet(az, kind, cidr string) map[string]any {
	return map[string]any{"availabilityZone": az, "type": kind, "cidrBlock": cidr}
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
