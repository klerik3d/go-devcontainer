package devcontainer

import (
	"fmt"
	"sort"
)

// FeatureNode is one feature in an installation-order computation. The
// caller is expected to have resolved the dependency closure already
// (dependsOn can pull in features not listed in devcontainer.json, which
// requires fetching manifests and is outside this library's scope).
type FeatureNode struct {
	// Ref identifies the feature. Matching against DependsOn,
	// InstallsAfter, and the override list is done by Ref.Resource(),
	// i.e. ignoring versions.
	Ref FeatureRef
	// DependsOn are hard dependencies: they must be present in the set and
	// install strictly earlier.
	DependsOn []FeatureRef
	// InstallsAfter are soft hints: they order this node after the named
	// features only if those are present in the set.
	InstallsAfter []FeatureRef
}

// InstallOrder computes the order in which features should be installed,
// following the spec's round-based algorithm: in each round, every feature
// whose dependencies are satisfied is installed, ordered first by their
// position in overrideFeatureInstallOrder (entries not listed come last)
// and then lexicographically by resource for determinism.
//
// It returns an error when a hard dependency is missing from the set or
// when dependsOn edges form a cycle. A cycle among installsAfter hints is
// not an error: the hints are relaxed for the stuck nodes, matching their
// advisory nature.
func InstallOrder(features []FeatureNode, override []FeatureRef) ([]FeatureNode, error) {
	present := make(map[string]bool, len(features))
	for _, f := range features {
		present[f.Ref.Resource()] = true
	}
	for _, f := range features {
		for _, dep := range f.DependsOn {
			if !present[dep.Resource()] {
				return nil, fmt.Errorf("devcontainer: feature %s depends on %s, which is not in the set (dependency closure not resolved?)", f.Ref.Raw, dep.Raw)
			}
		}
	}

	overrideIndex := func(f FeatureNode) int {
		for i, ref := range override {
			if ref.Resource() == f.Ref.Resource() {
				return i
			}
		}
		return len(override)
	}

	installed := make(map[string]bool, len(features))
	ordered := make([]FeatureNode, 0, len(features))
	remaining := append([]FeatureNode(nil), features...)

	satisfied := func(refs []FeatureRef, softOnly bool) bool {
		for _, ref := range refs {
			if softOnly && !present[ref.Resource()] {
				continue
			}
			if !installed[ref.Resource()] {
				return false
			}
		}
		return true
	}

	for len(remaining) > 0 {
		var round, next []FeatureNode
		for _, f := range remaining {
			if satisfied(f.DependsOn, false) && satisfied(f.InstallsAfter, true) {
				round = append(round, f)
			} else {
				next = append(next, f)
			}
		}
		if len(round) == 0 {
			// Hard dependencies alone cannot be stuck without a cycle, so
			// first try relaxing the advisory installsAfter hints.
			for _, f := range remaining {
				if satisfied(f.DependsOn, false) {
					round = append(round, f)
				}
			}
			if len(round) == 0 {
				return nil, fmt.Errorf("devcontainer: dependsOn cycle among features: %s", featureList(remaining))
			}
			next = nil
			for _, f := range remaining {
				if !satisfied(f.DependsOn, false) {
					next = append(next, f)
				}
			}
		}
		sort.SliceStable(round, func(i, j int) bool {
			oi, oj := overrideIndex(round[i]), overrideIndex(round[j])
			if oi != oj {
				return oi < oj
			}
			return round[i].Ref.Resource() < round[j].Ref.Resource()
		})
		for _, f := range round {
			installed[f.Ref.Resource()] = true
			ordered = append(ordered, f)
		}
		remaining = next
	}
	return ordered, nil
}

func featureList(nodes []FeatureNode) string {
	s := ""
	for i, f := range nodes {
		if i > 0 {
			s += ", "
		}
		s += f.Ref.Raw
	}
	return s
}
