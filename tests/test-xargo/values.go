package main

// defaultChartValues are the chart values of the Argo CD release for an Argo that sets only its required parameters,
// written out in full: a changed value can restart Argo CD in a user's cluster.
func defaultChartValues() map[string]any {
	return map[string]any{
		"applicationSet": map[string]any{
			"metrics": map[string]any{
				"enabled": true,
				"service": map[string]any{
					"annotations": map[string]any{"prometheus.io/scrape": "true"},
				},
			},
			"replicaCount": 1,
		},
		"configs": map[string]any{
			"cm": map[string]any{
				"resource.respectRBAC":               "normal",
				"application.resourceTrackingMethod": "annotation",
				"resource.customizations":            resourceCustomizations,
			},
			"params": map[string]any{"application.namespaces": "cluster-*"},
		},
		"controller": map[string]any{
			"volumes": []any{
				map[string]any{"name": "up-plugin", "emptyDir": map[string]any{}},
				map[string]any{"name": "up-home", "emptyDir": map[string]any{}},
			},
			"volumeMounts": []any{
				map[string]any{"name": "up-plugin", "mountPath": "/usr/local/bin/up", "subPath": "up"},
				map[string]any{"name": "up-home", "mountPath": "/home/argocd/.up"},
			},
			"initContainers": []any{
				map[string]any{
					"name":         "up-plugin",
					"image":        "xpkg.upbound.io/upbound/up-cli:v0.39.0-0.rc.0.102.g3f384b68",
					"command":      []any{"cp"},
					"args":         []any{"/usr/local/bin/up", "/plugin/up"},
					"volumeMounts": []any{map[string]any{"name": "up-plugin", "mountPath": "/plugin"}},
				},
			},
			"env": []any{map[string]any{"name": "ARGOCD_K8S_CLIENT_QPS", "value": "300"}},
			"metrics": map[string]any{
				"enabled": true,
				"service": map[string]any{
					"annotations": map[string]any{"prometheus.io/scrape": "true"},
				},
			},
			"replicas": 1,
		},
		"dex":      map[string]any{"enabled": false},
		"redis-ha": map[string]any{"enabled": true},
		"repoServer": map[string]any{
			"autoscaling": map[string]any{"enabled": true, "minReplicas": 1},
			"metrics": map[string]any{
				"enabled": true,
				"service": map[string]any{
					"annotations": map[string]any{"prometheus.io/scrape": "true"},
				},
			},
			"resources": map[string]any{
				"limits":   map[string]any{"cpu": "200m", "memory": "512Mi"},
				"requests": map[string]any{"cpu": "100m", "memory": "256Mi"},
			},
		},
		"server": map[string]any{
			"volumes": []any{
				map[string]any{"name": "up-plugin", "emptyDir": map[string]any{}},
				map[string]any{"name": "up-home", "emptyDir": map[string]any{}},
			},
			"volumeMounts": []any{
				map[string]any{"name": "up-plugin", "mountPath": "/usr/local/bin/up", "subPath": "up"},
				map[string]any{"name": "up-home", "mountPath": "/home/argocd/.up"},
			},
			"initContainers": []any{
				map[string]any{
					"name":         "up-plugin",
					"image":        "xpkg.upbound.io/upbound/up-cli:v0.39.0-0.rc.0.102.g3f384b68",
					"command":      []any{"cp"},
					"args":         []any{"/usr/local/bin/up", "/plugin/up"},
					"volumeMounts": []any{map[string]any{"name": "up-plugin", "mountPath": "/plugin"}},
				},
			},
			"autoscaling": map[string]any{"enabled": true, "minReplicas": 1},
			"ingress":     map[string]any{"enabled": true},
			"metrics": map[string]any{
				"enabled": true,
				"service": map[string]any{
					"annotations": map[string]any{"prometheus.io/scrape": "true"},
				},
			},
			"resources": map[string]any{
				"limits":   map[string]any{"cpu": "200m", "memory": "512Mi"},
				"requests": map[string]any{"cpu": "100m", "memory": "256Mi"},
			},
		},
	}
}

// resourceCustomizations are the health checks of Upbound and Crossplane resources. Argo CD gets them as one string, so
// it is compared byte for byte.
const resourceCustomizations = `"*.upbound.io/*":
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
`
