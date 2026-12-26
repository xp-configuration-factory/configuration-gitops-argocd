package main

import _ "embed"

// resourceCustomizations are the health checks, in Lua, that tell Argo CD when a
// resource of Upbound or Crossplane is healthy. They go into the argocd-cm
// ConfigMap as they are, as one string.
//
//go:embed resource-customizations.yaml
var resourceCustomizations string

// chartValues are the values of the argo-cd chart. A changed value can restart
// Argo CD in the user's cluster.
func chartValues(p *parameters) map[string]any {
	cm := map[string]any{
		"resource.respectRBAC":               "normal",
		"application.resourceTrackingMethod": "annotation",
		"resource.customizations":            resourceCustomizations,
	}
	setIfNotEmpty(cm, "oidc.config", p.oidcConfig)
	setIfNotEmpty(cm, "resource.inclusions", p.resourceInclusions)
	setIfNotEmpty(cm, "resource.exclusions", p.resourceExclusions)

	controller := map[string]any{
		"env":      []any{map[string]any{"name": "ARGOCD_K8S_CLIENT_QPS", "value": "300"}},
		"metrics":  scrapedMetrics(),
		"replicas": 1,
	}
	addUpPlugin(controller)

	server := map[string]any{
		"autoscaling": autoscaling(),
		"ingress":     map[string]any{"enabled": true},
		"metrics":     scrapedMetrics(),
		"resources":   podResources(),
	}
	addUpPlugin(server)

	values := map[string]any{
		"applicationSet": map[string]any{
			"metrics":      scrapedMetrics(),
			"replicaCount": 1,
		},
		"configs": map[string]any{
			"cm":     cm,
			"params": map[string]any{"application.namespaces": "cluster-*"},
		},
		"controller": controller,
		"dex":        map[string]any{"enabled": false},
		"redis-ha":   map[string]any{"enabled": p.highAvailability},
		"repoServer": map[string]any{
			"autoscaling": autoscaling(),
			"metrics":     scrapedMetrics(),
			"resources":   podResources(),
		},
		"server": server,
	}
	if p.ingressURL != "" {
		cm["url"] = "https://" + p.ingressURL
		server["url"] = p.ingressURL
		values["global"] = map[string]any{"domain": p.ingressURL}
	}
	return values
}

func setIfNotEmpty(values map[string]any, key, value string) {
	if value != "" {
		values[key] = value
	}
}

// addUpPlugin gives the pods of a chart component the up CLI, which an init
// container copies out of its image.
func addUpPlugin(component map[string]any) {
	component["volumes"] = []any{
		map[string]any{"name": "up-plugin", "emptyDir": map[string]any{}},
		map[string]any{"name": "up-home", "emptyDir": map[string]any{}},
	}
	component["volumeMounts"] = []any{
		map[string]any{"name": "up-plugin", "mountPath": "/usr/local/bin/up", "subPath": "up"},
		map[string]any{"name": "up-home", "mountPath": "/home/argocd/.up"},
	}
	component["initContainers"] = []any{
		map[string]any{
			"name":         "up-plugin",
			"image":        "xpkg.upbound.io/upbound/up-cli:v0.39.0-0.rc.0.102.g3f384b68",
			"command":      []any{"cp"},
			"args":         []any{"/usr/local/bin/up", "/plugin/up"},
			"volumeMounts": []any{map[string]any{"name": "up-plugin", "mountPath": "/plugin"}},
		},
	}
}

// scrapedMetrics turns on a component's metrics and has Prometheus scrape them.
func scrapedMetrics() map[string]any {
	return map[string]any{
		"enabled": true,
		"service": map[string]any{
			"annotations": map[string]any{"prometheus.io/scrape": "true"},
		},
	}
}

func autoscaling() map[string]any {
	return map[string]any{"enabled": true, "minReplicas": 1}
}

func podResources() map[string]any {
	return map[string]any{
		"limits":   map[string]any{"cpu": "200m", "memory": "512Mi"},
		"requests": map[string]any{"cpu": "100m", "memory": "256Mi"},
	}
}
