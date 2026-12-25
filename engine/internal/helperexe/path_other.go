//go:build !darwin && !linux

package helperexe

// Path is "": the helpers run in agentferry here.
func Path() string { return "" }
