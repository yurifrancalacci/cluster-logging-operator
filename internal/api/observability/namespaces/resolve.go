package namespaces

import (
	"context"
	"fmt"
	"sort"

	obs "github.com/openshift/cluster-logging-operator/api/observability/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// HasNamespaceSelector returns true if any application input include or exclude uses namespaceSelector.
func HasNamespaceSelector(spec obs.ClusterLogForwarderSpec) bool {
	for _, input := range spec.Inputs {
		if input.Type != obs.InputTypeApplication || input.Application == nil {
			continue
		}
		for _, entry := range input.Application.Includes {
			if entry.NamespaceSelector != nil {
				return true
			}
		}
		for _, entry := range input.Application.Excludes {
			if entry.NamespaceSelector != nil {
				return true
			}
		}
	}
	return false
}

// ResolveNamespaceSelectors expands namespaceSelector entries into explicit namespace names.
// The returned spec is a copy; the original spec is not modified.
func ResolveNamespaceSelectors(ctx context.Context, reader client.Reader, spec obs.ClusterLogForwarderSpec) (obs.ClusterLogForwarderSpec, error) {
	if !HasNamespaceSelector(spec) {
		return spec, nil
	}

	namespaceList := &corev1.NamespaceList{}
	if err := reader.List(ctx, namespaceList); err != nil {
		return spec, fmt.Errorf("failed to list namespaces: %w", err)
	}

	resolved := spec
	resolved.Inputs = make([]obs.InputSpec, len(spec.Inputs))
	copy(resolved.Inputs, spec.Inputs)

	for i, input := range resolved.Inputs {
		if input.Type != obs.InputTypeApplication || input.Application == nil {
			continue
		}
		app := *input.Application
		var err error
		if app.Includes, err = resolveEntries(ctx, namespaceList.Items, app.Includes, true); err != nil {
			return spec, fmt.Errorf("input %q includes: %w", input.Name, err)
		}
		if app.Excludes, err = resolveEntries(ctx, namespaceList.Items, app.Excludes, false); err != nil {
			return spec, fmt.Errorf("input %q excludes: %w", input.Name, err)
		}
		input.Application = &app
		resolved.Inputs[i] = input
	}

	return resolved, nil
}

func resolveEntries(_ context.Context, namespaces []corev1.Namespace, entries []obs.NamespaceContainerSpec, isInclude bool) ([]obs.NamespaceContainerSpec, error) {
	if len(entries) == 0 {
		return entries, nil
	}

	resolved := make([]obs.NamespaceContainerSpec, 0, len(entries))
	for _, entry := range entries {
		if entry.NamespaceSelector == nil {
			resolved = append(resolved, entry)
			continue
		}

		selector, err := metav1.LabelSelectorAsSelector(entry.NamespaceSelector)
		if err != nil {
			return nil, fmt.Errorf("invalid namespaceSelector: %w", err)
		}

		matched := matchedNamespaces(namespaces, selector)
		if len(matched) == 0 {
			if isInclude {
				continue
			}
			continue
		}

		for _, ns := range matched {
			resolved = append(resolved, obs.NamespaceContainerSpec{
				Namespace: ns,
				Container: entry.Container,
			})
		}
	}

	return resolved, nil
}

func matchedNamespaces(namespaces []corev1.Namespace, selector labels.Selector) []string {
	matched := make([]string, 0)
	for _, ns := range namespaces {
		if selector.Matches(labels.Set(ns.Labels)) {
			matched = append(matched, ns.Name)
		}
	}
	sort.Strings(matched)
	return matched
}
