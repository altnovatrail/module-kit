package moduleindex

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/modulepackage"
)

// RuleBundlesNotWithdrawn is the rule of the module index that a package new in a release breaks when
// it pins a widget bundle that a release of widgets has withdrawn.
const RuleBundlesNotWithdrawn = "module-index.bundles-not-withdrawn"

// WithdrawnBundles are the bundles of widget kinds that releases of widgets have withdrawn,
// withdrawn-bundles.json of the release of widgets that the modules pin: cumulative, the oldest
// withdrawal first.
type WithdrawnBundles struct {
	Withdrawn []WithdrawnBundle `json:"withdrawn"`
}

// A WithdrawnBundle is one bundle that a release of widgets published, and why it no longer reaches
// learners.
type WithdrawnBundle struct {
	Kind        string                    `json:"kind"`
	KindVersion string                    `json:"kind_version"`
	Digest      formatv0.Digest           `json:"digest"`
	Reason      formatv0.WithdrawalReason `json:"reason"`
}

// ReadWithdrawnBundles reads withdrawn-bundles.json of a release of widgets: a JSON text valid against
// withdrawn-bundles.schema.json of the widget protocol. Its error wraps ErrRelease: a list that cannot
// be read gives no index.
func ReadWithdrawnBundles(data []byte) (*WithdrawnBundles, error) {
	value, err := canonical.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("moduleindex: the withdrawn bundles are no JSON text: %v: %w", err, ErrRelease)
	}
	if errs := schema.ValidateProtocol("withdrawn-bundles.schema.json", value); len(errs) > 0 {
		return nil, fmt.Errorf("moduleindex: the withdrawn bundles are not valid against withdrawn-bundles.schema.json of the widget protocol: %s: %w",
			errs[0], ErrRelease)
	}
	list, err := schema.Decode[WithdrawnBundles](value)
	if err != nil {
		panic(fmt.Sprintf("moduleindex: withdrawn bundles that their schema accepts: %v", err))
	}
	return &list, nil
}

// bundlesOf gives the digests of the widget bundles that the listing of a package's device part
// pins, each once, in the order of their code units; nil when it pins none.
func bundlesOf(pkg *modulepackage.Package) []formatv0.Digest {
	var bundles []formatv0.Digest
	for _, files := range pkg.Listing.Widgets {
		bundles = append(bundles, files.Bundle.Digest)
	}
	// A digest is ASCII, so the order of its bytes is the order of its UTF-16 code units.
	slices.Sort(bundles)
	return slices.Compact(bundles)
}

// carryBundles carries the withdrawn bundles to the entries of a new index, once the release's own
// withdrawals are marked: no package new in the release pins one (module-index.bundles-not-withdrawn),
// and every entry not withdrawn that pins one is withdrawn for the reason of the first in the list's
// order that it pins; an entry withdrawn already keeps its reason. fresh are the entries that the
// release adds. A list that is nil while an entry pins a bundle is an error: the build has no way to
// know which bundles are withdrawn.
func carryBundles(modules map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry, fresh []releasedPackage,
	list *WithdrawnBundles) ([]Breach, error) {
	if list == nil {
		for _, id := range slices.Sorted(maps.Keys(modules)) {
			for _, version := range slices.Sorted(maps.Keys(modules[id])) {
				if len(modules[id][version].Bundles) > 0 {
					return nil, fmt.Errorf("moduleindex: %s %s pins a widget bundle, and the build is given no list of withdrawn bundles: %w",
						id, version, ErrRelease)
				}
			}
		}
		return nil, nil
	}
	reasons := map[formatv0.Digest]formatv0.WithdrawalReason{}
	var order []formatv0.Digest
	for _, w := range list.Withdrawn {
		if _, seen := reasons[w.Digest]; !seen {
			reasons[w.Digest] = w.Reason
			order = append(order, w.Digest)
		}
	}
	var breaches []Breach
	for _, p := range fresh {
		var pinned []string
		for _, digest := range p.entry.Bundles {
			if _, withdrawn := reasons[digest]; withdrawn {
				pinned = append(pinned, string(digest))
			}
		}
		if len(pinned) > 0 {
			breaches = append(breaches, Breach{Module: p.id, Version: p.version}.breaks(RuleBundlesNotWithdrawn,
				"it is new in the release, and pins the withdrawn bundle %s: the version would be withdrawn as it is published", strings.Join(pinned, ", ")))
		}
	}
	for id, versions := range modules {
		for version, entry := range versions {
			if entry.Withdrawn != nil {
				continue
			}
			for _, digest := range order {
				if slices.Contains(entry.Bundles, digest) {
					reason := reasons[digest]
					entry.Withdrawn = &reason
					modules[id][version] = entry
					break
				}
			}
		}
	}
	return breaches, nil
}
