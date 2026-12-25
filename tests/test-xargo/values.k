"""
The chart values of the Argo CD release for an XArgo that sets only its required parameters, written out in full: a
changed value can restart Argo CD in a user's cluster.
"""

# The health checks of Upbound and Crossplane resources. Argo CD gets them as one string, so it is compared byte for byte.
_resourceCustomizations = """
"*.upbound.io/*":
  health.lua: |
    health_status = {
      status = "Progressing",
      message = "Provisioning ..."
    }

    local function contains (table, val)
      for i, v in ipairs(table) do
        if v == val then
          return true
        end
      end
      return false
    end

    local has_no_status = {
      "ProviderConfig",
      "ProviderConfigUsage"
    }

    if obj.status == nil and contains(has_no_status, obj.kind) then
      health_status.status = "Healthy"
      health_status.message = "Resource is up-to-date."
      return health_status
    end

    if obj.status == nil or obj.status.conditions == nil then
      if obj.kind == "ProviderConfig" and obj.status.users ~= nil then
        health_status.status = "Healthy"
        health_status.message = "Resource is in use."
        return health_status
      end
      return health_status
    end

    for i, condition in ipairs(obj.status.conditions) do
      if condition.type == "LastAsyncOperation" then
        if condition.status == "False" then
          health_status.status = "Degraded"
          health_status.message = condition.message
          return health_status
        end
      end

      if condition.type == "Synced" then
        if condition.status == "False" then
          health_status.status = "Degraded"
          health_status.message = condition.message
          return health_status
        end
      end

      if condition.type == "Ready" then
        if condition.status == "True" then
          health_status.status = "Healthy"
          health_status.message = "Resource is up-to-date."
          return health_status
        end
      end
    end

    return health_status

"*.crossplane.io/*":
  health.lua: |
    health_status = {
      status = "Progressing",
      message = "Provisioning ..."
    }

    local function contains (table, val)
      for i, v in ipairs(table) do
        if v == val then
          return true
        end
      end
      return false
    end

    local has_no_status = {
      "Composition",
      "CompositionRevision",
      "DeploymentRuntimeConfig",
      "ControllerConfig"
    }
    if obj.status == nil and contains(has_no_status, obj.kind) then
        health_status.status = "Healthy"
        health_status.message = "Resource is up-to-date."
      return health_status
    end

    if obj.status == nil or obj.status.conditions == nil then
      return health_status
    end

    for i, condition in ipairs(obj.status.conditions) do
      if condition.type == "LastAsyncOperation" then
        if condition.status == "False" then
          health_status.status = "Degraded"
          health_status.message = condition.message
          return health_status
        end
      end

      if condition.type == "Synced" then
        if condition.status == "False" then
          health_status.status = "Degraded"
          health_status.message = condition.message
          return health_status
        end
      end

      if contains({"Ready", "Healthy", "Offered", "Established"}, condition.type) then
        if condition.status == "True" then
          health_status.status = "Healthy"
          health_status.message = "Resource is up-to-date."
          return health_status
        end
      end
    end

    return health_status
"""

defaults = {
    applicationSet = {
        metrics = {
            enabled = True
            service = {
                annotations = {
                    "prometheus.io/scrape" = "true"
                }
            }
        }
        replicaCount = 1
    }
    configs = {
        cm = {
            "resource.respectRBAC" = "normal"
            "application.resourceTrackingMethod" = "annotation"
            "resource.customizations" = _resourceCustomizations
        }
        params = {
            "application.namespaces" = "cluster-*"
        }
    }
    controller = {
        volumes = [
            {name = "up-plugin", emptyDir = {}}
            {name = "up-home", emptyDir = {}}
        ]
        volumeMounts = [
            {name = "up-plugin", mountPath = "/usr/local/bin/up", subPath = "up"}
            {name = "up-home", mountPath = "/home/argocd/.up"}
        ]
        initContainers = [
            {
                name = "up-plugin"
                image = "xpkg.upbound.io/upbound/up-cli:v0.39.0-0.rc.0.102.g3f384b68"
                command = ["cp"]
                args = ["/usr/local/bin/up", "/plugin/up"]
                volumeMounts = [{name = "up-plugin", mountPath = "/plugin"}]
            }
        ]
        env = [
            {name = "ARGOCD_K8S_CLIENT_QPS", value = "300"}
        ]
        metrics = {
            enabled = True
            service = {
                annotations = {
                    "prometheus.io/scrape" = "true"
                }
            }
        }
        replicas = 1
    }
    dex = {
        enabled = False
    }
    "redis-ha" = {
        enabled = True
    }
    repoServer = {
        autoscaling = {
            enabled = True
            minReplicas = 1
        }
        metrics = {
            enabled = True
            service = {
                annotations = {
                    "prometheus.io/scrape" = "true"
                }
            }
        }
        resources = {
            limits = {
                cpu = "200m"
                memory = "512Mi"
            }
            requests = {
                cpu = "100m"
                memory = "256Mi"
            }
        }
    }
    server = {
        volumes = [
            {name = "up-plugin", emptyDir = {}}
            {name = "up-home", emptyDir = {}}
        ]
        volumeMounts = [
            {name = "up-plugin", mountPath = "/usr/local/bin/up", subPath = "up"}
            {name = "up-home", mountPath = "/home/argocd/.up"}
        ]
        initContainers = [
            {
                name = "up-plugin"
                image = "xpkg.upbound.io/upbound/up-cli:v0.39.0-0.rc.0.102.g3f384b68"
                command = ["cp"]
                args = ["/usr/local/bin/up", "/plugin/up"]
                volumeMounts = [{name = "up-plugin", mountPath = "/plugin"}]
            }
        ]
        autoscaling = {
            enabled = True
            minReplicas = 1
        }
        ingress = {
            enabled = True
        }
        metrics = {
            enabled = True
            service = {
                annotations = {
                    "prometheus.io/scrape" = "true"
                }
            }
        }
        resources = {
            limits = {
                cpu = "200m"
                memory = "512Mi"
            }
            requests = {
                cpu = "100m"
                memory = "256Mi"
            }
        }
    }
}
