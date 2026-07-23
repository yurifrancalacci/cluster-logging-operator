package namespaces_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	obs "github.com/openshift/cluster-logging-operator/api/observability/v1"
	"github.com/openshift/cluster-logging-operator/internal/api/observability/namespaces"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = Describe("#ResolveNamespaceSelectors", func() {
	const (
		teamLabel = "team"
		envLabel  = "environment"
	)

	var (
		ctx    context.Context
		scheme *runtime.Scheme
	)

	BeforeEach(func() {
		ctx = context.TODO()
		scheme = runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(obs.AddToScheme(scheme)).To(Succeed())
	})

	newClient := func(namespaceObjects ...corev1.Namespace) client.Reader {
		objs := make([]runtime.Object, len(namespaceObjects))
		for i := range namespaceObjects {
			objs[i] = &namespaceObjects[i]
		}
		return fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(objs...).Build()
	}

	baseSpec := func(includes, excludes []obs.NamespaceContainerSpec) obs.ClusterLogForwarderSpec {
		return obs.ClusterLogForwarderSpec{
			Inputs: []obs.InputSpec{
				{
					Name: "myapp",
					Type: obs.InputTypeApplication,
					Application: &obs.Application{
						Includes: includes,
						Excludes: excludes,
					},
				},
			},
		}
	}

	It("should return the original spec when no namespaceSelector is used", func() {
		spec := baseSpec([]obs.NamespaceContainerSpec{{Namespace: "foo"}}, nil)
		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, newClient(), spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved).To(Equal(spec))
	})

	It("should expand includes matched by matchLabels", func() {
		client := newClient(
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "frontend-a", Labels: map[string]string{teamLabel: "frontend"}}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "frontend-b", Labels: map[string]string{teamLabel: "frontend"}}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "backend-a", Labels: map[string]string{teamLabel: "backend"}}},
		)
		spec := baseSpec([]obs.NamespaceContainerSpec{
			{
				NamespaceSelector: &metav1.LabelSelector{
					MatchLabels: map[string]string{teamLabel: "frontend"},
				},
				Container: "app",
			},
		}, nil)

		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, client, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "frontend-a", Container: "app"},
			{Namespace: "frontend-b", Container: "app"},
		}))
	})

	It("should expand excludes matched by matchExpressions In", func() {
		client := newClient(
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "prod-a", Labels: map[string]string{envLabel: "prod"}}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "qa-a", Labels: map[string]string{envLabel: "qa"}}},
		)
		spec := baseSpec(nil, []obs.NamespaceContainerSpec{
			{
				NamespaceSelector: &metav1.LabelSelector{
					MatchExpressions: []metav1.LabelSelectorRequirement{
						{Key: envLabel, Operator: metav1.LabelSelectorOpIn, Values: []string{"prod"}},
					},
				},
			},
		})

		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, client, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Excludes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "prod-a"},
		}))
	})

	It("should filter with matchExpressions NotIn, Exists, and DoesNotExist", func() {
		client := newClient(
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "with-team", Labels: map[string]string{teamLabel: "frontend", envLabel: "prod"}}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "without-team", Labels: map[string]string{envLabel: "prod"}}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "qa", Labels: map[string]string{teamLabel: "frontend", envLabel: "qa"}}},
		)

		notInSpec := baseSpec([]obs.NamespaceContainerSpec{
			{
				NamespaceSelector: &metav1.LabelSelector{
					MatchExpressions: []metav1.LabelSelectorRequirement{
						{Key: envLabel, Operator: metav1.LabelSelectorOpNotIn, Values: []string{"qa"}},
					},
				},
			},
		}, nil)
		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, client, notInSpec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "with-team"},
			{Namespace: "without-team"},
		}))

		existsSpec := baseSpec([]obs.NamespaceContainerSpec{
			{NamespaceSelector: &metav1.LabelSelector{
				MatchExpressions: []metav1.LabelSelectorRequirement{
					{Key: teamLabel, Operator: metav1.LabelSelectorOpExists},
				},
			}},
		}, nil)
		resolved, err = namespaces.ResolveNamespaceSelectors(ctx, client, existsSpec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "qa"},
			{Namespace: "with-team"},
		}))

		dneSpec := baseSpec([]obs.NamespaceContainerSpec{
			{NamespaceSelector: &metav1.LabelSelector{
				MatchExpressions: []metav1.LabelSelectorRequirement{
					{Key: teamLabel, Operator: metav1.LabelSelectorOpDoesNotExist},
				},
			}},
		}, nil)
		resolved, err = namespaces.ResolveNamespaceSelectors(ctx, client, dneSpec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "without-team"},
		}))
	})

	It("should match all namespaces when selector is empty", func() {
		client := newClient(
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "alpha"}},
			corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "beta"}},
		)
		spec := baseSpec([]obs.NamespaceContainerSpec{
			{NamespaceSelector: &metav1.LabelSelector{}},
		}, nil)

		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, client, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal([]obs.NamespaceContainerSpec{
			{Namespace: "alpha"},
			{Namespace: "beta"},
		}))
	})

	It("should produce no include entries when selector matches zero namespaces", func() {
		spec := baseSpec([]obs.NamespaceContainerSpec{
			{NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{teamLabel: "missing"},
			}},
		}, nil)
		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, newClient(), spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(BeEmpty())
	})

	It("should leave non-selector entries unchanged", func() {
		spec := baseSpec(
			[]obs.NamespaceContainerSpec{{Namespace: "foo", Container: "bar"}},
			[]obs.NamespaceContainerSpec{{Namespace: "baz"}},
		)
		resolved, err := namespaces.ResolveNamespaceSelectors(ctx, newClient(), spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Inputs[0].Application.Includes).To(Equal(spec.Inputs[0].Application.Includes))
		Expect(resolved.Inputs[0].Application.Excludes).To(Equal(spec.Inputs[0].Application.Excludes))
	})
})

var _ = Describe("#HasNamespaceSelector", func() {
	It("should detect namespaceSelector in includes and excludes", func() {
		specWithInclude := obs.ClusterLogForwarderSpec{
			Inputs: []obs.InputSpec{{
				Type: obs.InputTypeApplication,
				Application: &obs.Application{
					Includes: []obs.NamespaceContainerSpec{{NamespaceSelector: &metav1.LabelSelector{}}},
				},
			}},
		}
		specWithExclude := obs.ClusterLogForwarderSpec{
			Inputs: []obs.InputSpec{{
				Type: obs.InputTypeApplication,
				Application: &obs.Application{
					Excludes: []obs.NamespaceContainerSpec{{NamespaceSelector: &metav1.LabelSelector{}}},
				},
			}},
		}
		specWithout := obs.ClusterLogForwarderSpec{
			Inputs: []obs.InputSpec{{
				Type: obs.InputTypeApplication,
				Application: &obs.Application{
					Includes: []obs.NamespaceContainerSpec{{Namespace: "foo"}},
				},
			}},
		}

		Expect(namespaces.HasNamespaceSelector(specWithInclude)).To(BeTrue())
		Expect(namespaces.HasNamespaceSelector(specWithExclude)).To(BeTrue())
		Expect(namespaces.HasNamespaceSelector(specWithout)).To(BeFalse())
	})
})
