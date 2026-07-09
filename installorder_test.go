package devcontainer

import "testing"

func node(t *testing.T, ref string, dependsOn, installsAfter []string) FeatureNode {
	t.Helper()
	n := FeatureNode{Ref: mustRef(t, ref)}
	for _, r := range dependsOn {
		n.DependsOn = append(n.DependsOn, mustRef(t, r))
	}
	for _, r := range installsAfter {
		n.InstallsAfter = append(n.InstallsAfter, mustRef(t, r))
	}
	return n
}

func mustRef(t *testing.T, raw string) FeatureRef {
	t.Helper()
	ref, err := ParseFeatureRef(raw)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func order(t *testing.T, nodes []FeatureNode, override ...FeatureRef) []string {
	t.Helper()
	ordered, err := InstallOrder(nodes, override)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(ordered))
	for i, n := range ordered {
		out[i] = n.Ref.ID()
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestInstallOrderDependsOn(t *testing.T) {
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/b", []string{"ghcr.io/x/f/a"}, nil),
		node(t, "ghcr.io/x/f/a", nil, nil),
		node(t, "ghcr.io/x/f/c", []string{"ghcr.io/x/f/b:2"}, nil), // versions ignored in matching
	})
	if !equal(got, []string{"a", "b", "c"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderLexicographicRounds(t *testing.T) {
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/zeta", nil, nil),
		node(t, "ghcr.io/x/f/alpha", nil, nil),
		node(t, "ghcr.io/x/f/mid", nil, nil),
	})
	if !equal(got, []string{"alpha", "mid", "zeta"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderOverride(t *testing.T) {
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/a", nil, nil),
		node(t, "ghcr.io/x/f/b", nil, nil),
		node(t, "ghcr.io/x/f/c", nil, nil),
	}, mustRef(t, "ghcr.io/x/f/c"), mustRef(t, "ghcr.io/x/f/b"))
	if !equal(got, []string{"c", "b", "a"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderOverrideRespectsDependsOn(t *testing.T) {
	// c is overridden to come first but depends on a: a must still precede.
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/a", nil, nil),
		node(t, "ghcr.io/x/f/b", nil, nil),
		node(t, "ghcr.io/x/f/c", []string{"ghcr.io/x/f/a"}, nil),
	}, mustRef(t, "ghcr.io/x/f/c"))
	if !equal(got, []string{"a", "b", "c"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderInstallsAfter(t *testing.T) {
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/a", nil, []string{"ghcr.io/x/f/b"}),
		node(t, "ghcr.io/x/f/b", nil, nil),
		// Hints to absent features are ignored.
		node(t, "ghcr.io/x/f/c", nil, []string{"ghcr.io/x/f/absent"}),
	})
	if !equal(got, []string{"b", "c", "a"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderSoftCycleRelaxed(t *testing.T) {
	got := order(t, []FeatureNode{
		node(t, "ghcr.io/x/f/a", nil, []string{"ghcr.io/x/f/b"}),
		node(t, "ghcr.io/x/f/b", nil, []string{"ghcr.io/x/f/a"}),
	})
	if !equal(got, []string{"a", "b"}) {
		t.Errorf("order = %v", got)
	}
}

func TestInstallOrderErrors(t *testing.T) {
	if _, err := InstallOrder([]FeatureNode{
		node(t, "ghcr.io/x/f/a", []string{"ghcr.io/x/f/missing"}, nil),
	}, nil); err == nil {
		t.Error("missing dependency: want error")
	}

	if _, err := InstallOrder([]FeatureNode{
		node(t, "ghcr.io/x/f/a", []string{"ghcr.io/x/f/b"}, nil),
		node(t, "ghcr.io/x/f/b", []string{"ghcr.io/x/f/a"}, nil),
	}, nil); err == nil {
		t.Error("dependsOn cycle: want error")
	}
}
