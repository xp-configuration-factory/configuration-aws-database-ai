package main

// statusOf is the XR's status by field path. This function writes none: the
// metrics come from a later pipeline step, and what a consumer needs to connect
// is in the connection Secret.
func statusOf(*input) map[string]any { return nil }
