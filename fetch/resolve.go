package fetch

import (
	"context"
	"fmt"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

// ResolvedFeature is one feature of a resolved configuration: the fetched
// artifact plus the option values requested for it.
type ResolvedFeature struct {
	*Fetched
	// Options are the values from devcontainer.json for features listed
	// there, or from the depending feature's dependsOn entry for features
	// pulled in as dependencies.
	Options devcontainer.FeatureOptions
}

// ResolveFeatures fetches the configuration's features, expands their
// dependsOn closure, and returns them in installation order.
func (c *Client) ResolveFeatures(ctx context.Context, d *devcontainer.DevContainer) ([]*ResolvedFeature, error) {
	refs, err := d.FeatureRefs()
	if err != nil {
		return nil, err
	}

	// Breadth-first fetch of the dependency closure, deduplicating by
	// version-independent resource identity.
	byResource := make(map[string]*ResolvedFeature)
	var queue []devcontainer.FeatureRef
	for raw, ref := range refs {
		options, err := devcontainer.DecodeFeatureOptions(d.Features[raw])
		if err != nil {
			return nil, err
		}
		byResource[ref.Resource()] = &ResolvedFeature{Options: options}
		queue = append(queue, ref)
	}
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		entry := byResource[ref.Resource()]
		if entry.Fetched != nil {
			continue
		}
		if entry.Fetched, err = c.Fetch(ctx, ref); err != nil {
			return nil, err
		}
		for rawDep, rawOptions := range entry.Manifest.DependsOn {
			depRef, err := devcontainer.ParseFeatureRef(rawDep)
			if err != nil {
				return nil, fmt.Errorf("fetch: %s: dependsOn: %w", ref.Raw, err)
			}
			if _, seen := byResource[depRef.Resource()]; seen {
				continue
			}
			options, err := devcontainer.DecodeFeatureOptions(rawOptions)
			if err != nil {
				return nil, fmt.Errorf("fetch: %s: dependsOn %s: %w", ref.Raw, rawDep, err)
			}
			byResource[depRef.Resource()] = &ResolvedFeature{Options: options}
			queue = append(queue, depRef)
		}
	}

	// Order the closure with the core algorithm.
	var nodes []devcontainer.FeatureNode
	for _, entry := range byResource {
		node := devcontainer.FeatureNode{Ref: entry.Ref}
		for rawDep := range entry.Manifest.DependsOn {
			depRef, err := devcontainer.ParseFeatureRef(rawDep)
			if err != nil {
				return nil, err
			}
			node.DependsOn = append(node.DependsOn, depRef)
		}
		for _, rawAfter := range entry.Manifest.InstallsAfter {
			afterRef, err := devcontainer.ParseFeatureRef(rawAfter)
			if err != nil {
				return nil, fmt.Errorf("fetch: %s: installsAfter: %w", entry.Ref.Raw, err)
			}
			node.InstallsAfter = append(node.InstallsAfter, afterRef)
		}
		nodes = append(nodes, node)
	}
	var override []devcontainer.FeatureRef
	for _, raw := range d.OverrideFeatureInstallOrder {
		ref, err := devcontainer.ParseFeatureRef(raw)
		if err != nil {
			return nil, fmt.Errorf("fetch: overrideFeatureInstallOrder: %w", err)
		}
		override = append(override, ref)
	}
	ordered, err := devcontainer.InstallOrder(nodes, override)
	if err != nil {
		return nil, err
	}

	out := make([]*ResolvedFeature, len(ordered))
	for i, node := range ordered {
		out[i] = byResource[node.Ref.Resource()]
	}
	return out, nil
}

// Lockfile builds a devcontainer-lock.json document pinning the resolved
// features that came from a remote source.
func Lockfile(features []*ResolvedFeature) *devcontainer.Lockfile {
	l := &devcontainer.Lockfile{Features: make(map[string]devcontainer.LockfileEntry)}
	for _, f := range features {
		if f.Integrity == "" {
			continue // local features are not pinned
		}
		l.Features[f.Ref.Raw] = f.LockfileEntry()
	}
	return l
}
