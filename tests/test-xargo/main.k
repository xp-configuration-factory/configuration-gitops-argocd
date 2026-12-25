import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import models.io.upbound.platform.gitops.v1alpha1 as gitopsv1alpha1
import models.io.crossplane.helmm.v1beta1 as helmv1beta1
import models.io.crossplane.kubernetesm.v1alpha1 as kubernetesv1alpha1
import values

_baseSpec = {
    compositionPath: "apis/composition.yaml"
    xrdPath: "apis/definition.yaml"
    timeoutSeconds: 60
    validate: False
}

# An assertion passes when the render has more keys than it names. exact adds the names of the keys to every map of an
# expected value, so that a surplus key fails too.
exact = lambda value: any -> any {
    {
        **{k: exact(v) for k, v in value}
        "(join(', ', sort(keys(@))))" = ", ".join(sorted([k for k in value]))
    } if typeof(value) == "dict" else [exact(v) for v in value] if typeof(value) == "list" else value
}

# The XR composes the release and the ApplicationSet, and nothing else.
_composesTwoResources = lambda name: str -> any {
    {
        apiVersion = "gitops.platform.upbound.io/v1alpha1"
        kind = "Argo"
        metadata = {
            name = name
            namespace = "default"
        }
        spec.crossplane = {"(length(resourceRefs))" = 2}
    }
}

_release = lambda providerConfigName: str, managementPolicies: [str], version: str, chartValues: any -> any {
    helmv1beta1.Release{
        metadata.annotations = {
            "crossplane.io/composition-resource-name" = "releaseArgo"
            "crossplane.io/external-name" = "argocd"
        }
        spec = {
            managementPolicies = managementPolicies
            providerConfigRef = {
                kind = "ProviderConfig"
                name = providerConfigName
            }
            forProvider = {
                namespace = "argocd"
                chart = {
                    name = "argo-cd"
                    repository = "https://argoproj.github.io/argo-helm"
                    version = version
                }
                values = chartValues
            }
        }
    }
}

# git is the Git generator of the ApplicationSet. The ApplicationSet has the name of the ProviderConfig.
_applicationSet = lambda providerConfigName: str, managementPolicies: [str], git: any -> any {
    object = kubernetesv1alpha1.Object{
        spec = {
            managementPolicies = managementPolicies
            providerConfigRef = {
                kind = "ProviderConfig"
                name = providerConfigName
            }
            forProvider.manifest = exact({
                apiVersion = "argoproj.io/v1alpha1"
                kind = "ApplicationSet"
                metadata = {
                    namespace = "argocd"
                    name = providerConfigName
                }
                spec = {
                    generators = [
                        {
                            matrix.generators = [
                                {git = git}
                                {
                                    list = {
                                        elements = []
                                        elementsYaml = "{{ .key.components | toJson }}"
                                    }
                                }
                            ]
                        }
                    ]
                    goTemplate = True
                    goTemplateOptions = ["missingkey=error"]
                    template = {
                        metadata.name = "{{.name}}"
                        spec = {
                            destination = {
                                namespace = "{{.namespace}}"
                                server = "{{.server}}"
                            }
                            project = "{{.project}}"
                            source = {
                                repoURL = "{{.repoUrl}}"
                                targetRevision = "{{.version}}"
                                path = "{{.folder}}"
                            }
                            syncPolicy = {
                                automated.selfHeal = True
                                syncOptions = ["CreateNamespace=true"]
                            }
                        }
                    }
                }
            })
        }
    }
    # The model of the metadata has no room for the check that the Object has no external name.
    {
        **object
        metadata = {
            annotations = {"crossplane.io/composition-resource-name" = "argoApplicationSet"}
            "(annotations.\"crossplane.io/external-name\" == null)" = True
        }
    }
}

_exampleGit = {
    repoURL = "https://github.com/upbound/configuration-gitops-argocd.git"
    revision = "HEAD"
    files = [{path = "gitops"}]
}

# The tests of the examples.
_examples = [
    metav1alpha1.CompositionTest{
        metadata.name: "test-xargo"
        spec = {
            **_baseSpec
            xrPath: "examples/argocd-xr.yaml"
            assertResources: [
                gitopsv1alpha1.Argo{
                    metadata = {
                        name = "configuration-gitops-argocd"
                        namespace = "default"
                    }
                    spec.parameters = {
                        providerConfigName = "configuration-gitops-argocd"
                        managementPolicies = ["*"]
                        operators.argocd.version = "7.1.1"
                        source.git = {
                            url = "https://github.com/upbound/configuration-gitops-argocd.git"
                            path = "gitops"
                            ref.name = "HEAD"
                        }
                    }
                }
                _composesTwoResources("configuration-gitops-argocd")
                _release("configuration-gitops-argocd", ["*"], "7.1.1", exact(values.defaults))
                _applicationSet("configuration-gitops-argocd", ["*"], _exampleGit)
            ]
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-xargo-withoidc"
        spec = {
            **_baseSpec
            xrPath: "examples/argocd-withoidc-xr.yaml"
            assertResources: [
                _composesTwoResources("configuration-gitops-argocd")
                _release("configuration-gitops-argocd", ["*"], "7.1.1", exact(values.defaults | {
                    configs.cm: {
                        url = "https://configuration-gitops-argocd.example.com"
                        "oidc.config" = """\
name: Keycloak
issuer: https://configuration-gitops-argocd.example.com/realms/master
clientID: argocd
clientSecret: 0000000000000000000
requestedScopes: ['openid', 'profile', 'email', 'groups']
"""
                        "resource.inclusions" = """\
- apiGroups:
  - "*"
  kinds:
  - Provider
  - Function
  - Configuration
  - CompositeResourceDefinition
  - Composition
  clusters:
  - "ctp-*"
"""
                        "resource.exclusions" = """\
- kinds:
  - ProviderConfigUsage
  apiGroups:
  - "*"
- kinds:
  - "Nodes"
  apiGroups:
  - "*"
  clusters:
  - "ctp-*"
"""
                    }
                    server.url = "configuration-gitops-argocd.example.com"
                    global.domain = "configuration-gitops-argocd.example.com"
                }))
                _applicationSet("configuration-gitops-argocd", ["*"], _exampleGit)
            ]
        }
    }
]

# The inputs that no example has. Each case is an Argo that sets the required parameters and those in parameters, and
# what it renders: by default the same as an Argo with the required parameters alone. The parameters of a case replace
# the required ones as a whole, so that a case can leave one out of source.git.
_requiredParameters = {
    providerConfigName = "team-a"
    source.git = {
        url = "https://git.example.com/team-a/apps.git"
        path = "clusters"
        ref.name = "main"
    }
}

schema Case:
    name: str
    xrName: str = "argo"
    parameters: any
    providerConfigName: str = "team-a"
    managementPolicies: [str] = ["*"]
    version: str = "7.1.1"
    chartValues: any = {}
    git: any = {
        repoURL = "https://git.example.com/team-a/apps.git"
        revision = "main"
        files = [{path = "clusters"}]
    }

_cases = [
    Case{
        name = "every-parameter"
        xrName = "argo-of-team-b"
        parameters = {
            providerConfigName = "team-b-cluster"
            managementPolicies = ["Create", "Observe", "Update", "LateInitialize"]
            highAvailability = False
            operators.argocd.version = "7.3.11"
            source.git = {
                url = "https://git.example.com/team-b/platform.git"
                path = "environments/production"
                ref.name = "v1.2.3"
            }
        }
        providerConfigName = "team-b-cluster"
        managementPolicies = ["Create", "Observe", "Update", "LateInitialize"]
        version = "7.3.11"
        chartValues = {"redis-ha" = {enabled = False}}
        git = {
            repoURL = "https://git.example.com/team-b/platform.git"
            revision = "v1.2.3"
            files = [{path = "environments/production"}]
        }
    }
    # An empty string counts as not set, for each of the four on its own.
    Case{
        name = "empty-exclusions"
        parameters = {
            ingressUrl = "argocd.team-a.example.com"
            resourceInclusions = "- kinds: [Deployment]\n"
            resourceExclusions = ""
        }
        chartValues = {
            configs.cm: {
                url = "https://argocd.team-a.example.com"
                "resource.inclusions" = "- kinds: [Deployment]\n"
            }
            server.url = "argocd.team-a.example.com"
            global.domain = "argocd.team-a.example.com"
        }
    }
    Case{
        name = "empty-ingress-url-and-inclusions"
        parameters = {
            ingressUrl = ""
            resourceInclusions = ""
            resourceExclusions = "- kinds: [Event]\n"
        }
        chartValues = {configs.cm: {"resource.exclusions" = "- kinds: [Event]\n"}}
    }
    Case{
        name = "empty-oidc-config"
        parameters = {
            oidcConfig = ""
            resourceInclusions = "- kinds: [Job]\n"
        }
        chartValues = {configs.cm: {"resource.inclusions" = "- kinds: [Job]\n"}}
    }
    # A reference to a key of a Secret reaches Argo CD as written.
    Case{
        name = "oidc-config-with-secret-reference"
        parameters = {
            oidcConfig = "issuer: https://login.team-a.example.com\nclientID: team-a\nclientSecret: $team-a-oidc:clientSecret\n"
        }
        chartValues = {
            configs.cm: {
                "oidc.config" = "issuer: https://login.team-a.example.com\nclientID: team-a\nclientSecret: $team-a-oidc:clientSecret\n"
            }
        }
    }
    Case{
        name = "no-path-ref-name-or-version"
        parameters = {
            operators = {}
            source.git = {
                url = "https://git.example.com/team-a/apps.git"
                ref = {}
            }
        }
        git = {
            repoURL = "https://git.example.com/team-a/apps.git"
            files = [{path = "/"}]
        }
    }
    Case{
        name = "empty-path"
        parameters = {
            source.git = {
                url = "https://git.example.com/team-a/apps.git"
                path = ""
                ref.name = "main"
            }
        }
        git = {
            repoURL = "https://git.example.com/team-a/apps.git"
            revision = "main"
            files = [{path = "/"}]
        }
    }
    # A list that isn't longer than the default replaces it, and doesn't merge with it.
    Case{
        name = "observe-only"
        parameters = {managementPolicies = ["Observe"]}
        managementPolicies = ["Observe"]
    }
    # No policy at all pauses both resources.
    Case{
        name = "no-management-policy"
        parameters = {managementPolicies = []}
        managementPolicies = []
    }
    # Nothing reads the kubeconfig Secret.
    Case{
        name = "kubeconfig-secret"
        parameters = {
            kubeConfigSecretRef = {
                name = "team-a-kubeconfig"
                key = "config"
            }
        }
    }
]

items = _examples + [
    metav1alpha1.CompositionTest{
        metadata.name: "test-xargo-${c.name}"
        spec = {
            **_baseSpec
            xr: {
                apiVersion: "gitops.platform.upbound.io/v1alpha1"
                kind: "Argo"
                metadata: {
                    name: c.xrName
                    namespace: "default"
                }
                spec.parameters: {k: c.parameters[k] if k in c.parameters else _requiredParameters[k] for k in [*_requiredParameters, *c.parameters]}
            }
            assertResources: [
                _composesTwoResources(c.xrName)
                _release(c.providerConfigName, c.managementPolicies, c.version, exact(values.defaults | c.chartValues))
                _applicationSet(c.providerConfigName, c.managementPolicies, c.git)
            ]
        }
    }
    for c in _cases
]
