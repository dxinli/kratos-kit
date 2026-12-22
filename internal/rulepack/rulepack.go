// Package rulepack owns the capability rule pack vocabulary, their canonical
// order, and the activation derivation shared by preset queries, blueprints
// and documentation rendering.
package rulepack

import (
	"fmt"
	"slices"
)

// Capability rule pack names in canonical output order.
const (
	ServiceData     = "service-data"
	Messaging       = "messaging"
	InterfaceClient = "interface-client"
	APIPolicies     = "api-policies"
)

var canonical = []string{ServiceData, Messaging, InterfaceClient, APIPolicies}

// All returns the known capability rule packs in canonical order.
func All() []string { return slices.Clone(canonical) }

// Known reports whether name is a known capability rule pack.
func Known(name string) bool { return slices.Contains(canonical, name) }

// Sort deduplicates names and returns them in canonical order. Unknown names
// are dropped; validation checks pack names before Sort is called.
func Sort(names []string) []string {
	present := make(map[string]struct{}, len(names))
	for _, name := range names {
		present[name] = struct{}{}
	}
	out := make([]string, 0, len(present))
	for _, name := range canonical {
		if _, ok := present[name]; ok {
			out = append(out, name)
		}
	}
	return out
}

// Derive returns the capability packs activated by the union of the given
// component contributions, app layers and explicit extra packs, deduplicated
// and ordered canonically. An unknown pack name is an error.
func Derive(componentPacks, layers, extraPacks []string) ([]string, error) {
	all := make([]string, 0, len(componentPacks)+len(extraPacks)+1)
	for _, pack := range componentPacks {
		if !Known(pack) {
			return nil, fmt.Errorf("unknown capability rule pack %q", pack)
		}
		all = append(all, pack)
	}
	for _, layer := range layers {
		if layer == "interface" {
			all = append(all, InterfaceClient)
		}
	}
	for _, pack := range extraPacks {
		if !Known(pack) {
			return nil, fmt.Errorf("unknown capability rule pack %q", pack)
		}
		all = append(all, pack)
	}
	return Sort(all), nil
}
