package main

// statusOf is the XR's status by field path. The function reports nothing of its
// own: the XRD has only the conditions, which Crossplane sets.
func statusOf(*input) map[string]any { return nil }
