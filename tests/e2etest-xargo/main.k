import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import models.io.upbound.platform.gitops.v1alpha1 as gitopsv1alpha1


_items = [
    metav1alpha1.E2ETest{
        metadata.name: "argocd-e2e-test"
        spec= {
            crossplane = {
                version = "2.5.0-up.1"
                autoUpgrade.channel = "None"
            }
            defaultConditions: ["Ready"]
            manifests: [
                {
                    apiVersion: "aws.platform.upbound.io/v1alpha1"
                    kind: "EKS"
                    metadata: {
                        name: "configuration-gitops-argocd-cluster"
                        namespace: "default"
                    }
                    spec = {
                        parameters = {
                            accessConfig = {
                                authenticationMode = "API_AND_CONFIG_MAP"
                                bootstrapClusterCreatorAdminPermissions = True
                            }
                            id = "uptest-gitops-argocd-cluster"
                            nodes = {
                                count = 1
                                instanceType = "t3.small"
                            }
                            region = "us-west-1"
                            version = "1.33"
                        }
                    }
                }
                gitopsv1alpha1.Argo {
                    metadata = {
                        name = "test-argocd-instance"
                        namespace = "default"
                    }
                    spec = {
                        parameters = {
                            providerConfigName = "uptest-gitops-argocd-cluster"
                            managementPolicies = ["*"]
                            # Single Redis: the test cluster has one node, and redis-ha
                            # needs three (hard pod anti-affinity).
                            highAvailability = False
                            operators = {
                                argocd = { version = "7.1.1" }
                            }
                            source = {
                                git = {
                                    # The ApplicationSet's git files generator reads this
                                    # file; its one component deploys a ConfigMap (plain
                                    # Kubernetes objects: the EKS cluster has no Crossplane).
                                    url = "https://github.com/upbound/configuration-gitops-argocd.git"
                                    path = "tests/fixtures/argo-sync/components.yaml"
                                    ref = {
                                        name = "main"
                                    }
                                }
                            }
                        }
                    }
                }
                # Ready only once Argo CD has synced the fixture's ConfigMap into the
                # EKS cluster, so the test proves Argo CD actually syncs.
                {
                    apiVersion: "kubernetes.m.crossplane.io/v1alpha1"
                    kind: "Object"
                    metadata: {
                        name: "argo-e2e-sync-configmap"
                        namespace: "default"
                    }
                    spec = {
                        managementPolicies = ["Observe"]
                        providerConfigRef = {
                            kind = "ProviderConfig"
                            name = "uptest-gitops-argocd-cluster"
                        }
                        forProvider.manifest = {
                            apiVersion = "v1"
                            kind = "ConfigMap"
                            metadata = {
                                name = "argo-e2e-sync"
                                namespace = "argo-e2e-sync"
                            }
                        }
                    }
                }
            ]
            # Installed before the test manifests, so Network and EKS exist when they apply.
            initResources: [
                {
                    apiVersion: "pkg.crossplane.io/v1"
                    kind: "Configuration"
                    metadata.name: "configuration-aws-eks"
                    spec.package: "xpkg.upbound.io/upbound/configuration-aws-eks:v2.4.0"
                }
                {
                    apiVersion: "pkg.crossplane.io/v1"
                    kind: "Configuration"
                    metadata.name: "configuration-aws-network"
                    spec.package: "xpkg.upbound.io/upbound/configuration-aws-network:v2.2.0"
                }
                # A dependency of both, listed so that its API and the permission for it
                # are there when the ProviderConfig is applied.
                {
                    apiVersion: "pkg.crossplane.io/v1"
                    kind: "Provider"
                    metadata.name: "upbound-provider-family-aws"
                    spec.package: "xpkg.upbound.io/upbound/provider-family-aws:v2.11.0"
                }
            ]
            extraResources: [
                {
                    apiVersion: "aws.m.upbound.io/v1beta1"
                    kind: "ProviderConfig"
                    metadata: {
                        name: "default"
                        namespace: "default"
                    }
                    spec.credentials = {
                        source = "Upbound"
                        upbound = {
                            webIdentity = {
                                roleARN = "arn:aws:iam::609897127049:role/solutions-e2e-provider-aws"
                            }
                        }
                    }
                }
                # Not a manifest: up deletes manifests all at once, and in-cluster
                # controllers (public subnets) lose the AWS APIs with the network's
                # routes before they delete their volumes and load balancers. The
                # workflow deletes extraResources after everything else.
                {
                    apiVersion: "aws.platform.upbound.io/v1alpha1"
                    kind: "Network"
                    metadata: {
                        name: "configuration-gitops-argocd-network"
                        namespace: "default"
                    }
                    spec.parameters = {
                        id: "uptest-gitops-argocd-cluster"
                        region: "us-west-1"
                        vpcCidrBlock: "192.168.0.0/16"
                        subnets: [
                            {
                                availabilityZone: "us-west-1b"
                                type: "public"
                                cidrBlock: "192.168.0.0/18"
                            }
                            {
                                availabilityZone: "us-west-1c"
                                type: "public"
                                cidrBlock: "192.168.64.0/18"
                            }
                            {
                                availabilityZone: "us-west-1b"
                                type: "private"
                                cidrBlock: "192.168.128.0/18"
                            }
                            {
                                availabilityZone: "us-west-1c"
                                type: "private"
                                cidrBlock: "192.168.192.0/18"
                            }
                        ]
                    }
                }
            ]
            skipDelete: False
            # EKS node group + cluster + VPC take ~12–15 min to delete; up's default
            # (600 s) tears the control plane down earlier and leaks them.
            cleanupTimeoutSeconds: 2700
            timeoutSeconds: 4500
        }
    }
]
items= _items