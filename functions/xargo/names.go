package main

import "github.com/crossplane/function-sdk-go/resource"

// The composition resource names. Renaming one replaces the live resource, which
// uninstalls Argo CD or removes its Applications.
const (
	keyRelease        resource.Name = "releaseArgo"
	keyApplicationSet resource.Name = "argoApplicationSet"
)

// argoNamespace is the namespace in the target cluster that Argo CD is installed
// into.
const argoNamespace = "argocd"
