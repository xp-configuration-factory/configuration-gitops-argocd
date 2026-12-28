# ArgoCD GitOps Configuration

This repository contains an Upbound project, tailored for users establishing their initial control plane with [Upbound](https://cloud.upbound.io). This configuration deploys fully managed [ArgoCD](https://argo-cd.readthedocs.io/) GitOps resources.

## Overview

The core components of a custom API in [Upbound Project](https://docs.upbound.io/learn/control-plane-project/) include:

- **CompositeResourceDefinition (XRD):** Defines the API's structure.
- **Composition(s):** Configures the Functions Pipeline
- **Embedded Function(s):** Encapsulates the Composition logic and implementation within a self-contained, reusable unit

In this specific configuration, the API contains:

- **an [`Argo`](/apis/definition.yaml) custom resource type:** a namespaced Crossplane v2 API
- **Composition:** Configured in [/apis/composition.yaml](/apis/composition.yaml)
- **Embedded Function:** The Composition logic is encapsulated within an [embedded function](/functions/xargo/) written in Go

## Usage

The package needs Crossplane v2.0.3 or later, and v1 of `provider-helm` and `provider-kubernetes`. An `Argo` installs Argo CD into the cluster that two `ProviderConfig`s point to:

```yaml
apiVersion: gitops.platform.upbound.io/v1alpha1
kind: Argo
metadata:
  name: my-argocd
  namespace: default
spec:
  parameters:
    providerConfigName: my-cluster
    source:
      git:
        url: https://github.com/upbound/configuration-gitops-argocd.git
        path: gitops
        ref:
          name: HEAD
```

- `providerConfigName` is the name of both a `helm.m.crossplane.io/v1beta1` and a `kubernetes.m.crossplane.io/v1alpha1` `ProviderConfig`. They are namespaced and must be in the namespace of the `Argo`. A `ClusterProviderConfig` isn't used.
- `managementPolicies` says what Crossplane may do with the Helm release and the `ApplicationSet`. The default, `["*"]`, uninstalls Argo CD when the `Argo` is deleted. `["Create", "Observe", "Update", "LateInitialize"]` leaves it in place.

## Moving from XArgo

`Argo` replaces the cluster-scoped `XArgo` of v1.1.0 and earlier. This is a breaking change: Crossplane converts nothing, so every `XArgo` has to be replaced by hand. The parameters are the same, except that `managementPolicies` takes the place of `deletionPolicy`.

An `Argo` can take over the Argo CD that an `XArgo` installed, because the names in the target cluster are the same: the Helm release is always `argocd` in the namespace `argocd`, and the `ApplicationSet` is named after `providerConfigName`.

> **These steps have not been tried on a cluster.** They follow from the fixed names and from the code of the function. Try them on a cluster you can lose first.

Do steps 1 and 2 **before** you upgrade the package. The new version no longer reads `deletionPolicy`, so after the upgrade you can't set `Orphan` through the `XArgo` any more.

1. Set `deletionPolicy: Orphan` on the `XArgo`, and wait until both composed resources show it. With the default, `Delete`, step 2 uninstalls Argo CD.

   ```shell
   kubectl patch xargo <name> --type merge -p '{"spec":{"parameters":{"deletionPolicy":"Orphan"}}}'
   kubectl get releases.helm.crossplane.io,objects.kubernetes.crossplane.io -l crossplane.io/composite=<name> \
     -o custom-columns=KIND:.kind,NAME:.metadata.name,DELETIONPOLICY:.spec.deletionPolicy
   ```

2. Delete the `XArgo`. Argo CD and its `ApplicationSet` stay in the target cluster.
3. Upgrade the control plane to Crossplane v2.0.3 or later if it runs an older version, then upgrade this package.
4. In the namespace of the future `Argo`, create a `ProviderConfig` of `helm.m.crossplane.io/v1beta1` and one of `kubernetes.m.crossplane.io/v1alpha1`, both with the name in `providerConfigName`. They have the same `spec` fields as the cluster-scoped ones, which an `Argo` doesn't use.
5. Create the `Argo` with the parameters of the `XArgo`, without `deletionPolicy`. Keep `providerConfigName` as it was: another name creates a second `ApplicationSet`. To go on orphaning Argo CD on deletion, set `managementPolicies` as shown above.

## Deployment

- Execute `up project run`
- Alternatively, install the Configuration from the [Upbound Marketplace](https://marketplace.upbound.io/configurations/upbound/configuration-gitops-argocd)
- Check [examples](/examples/) for example XR(Composite Resource)

## Testing

The configuration can be tested using:

- `up composition render --xrd=apis/definition.yaml apis/composition.yaml examples/argocd-xr.yaml` to render the composition
- `up test run tests/test-xargo` to run the composition tests in [tests/test-xargo/](/tests/test-xargo/)
- `up test run tests/e2etest-xargo --e2e` to run the end-to-end test in [tests/e2etest-xargo/](/tests/e2etest-xargo/). It creates a network and an EKS cluster in AWS, with the IAM role set in its `main.go`

## Next steps

This repository serves as a foundational step. To enhance your configuration, consider:

1. create new API definitions in this same repo
2. editing the existing API definition to your needs

To learn more about how to build APIs for your managed control planes in Upbound, read the guide on [Upbound's docs](https://docs.upbound.io/).
