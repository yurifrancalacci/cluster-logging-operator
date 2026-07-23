package inputs

import (
	"fmt"
	"regexp"
	"strings"

	obs "github.com/openshift/cluster-logging-operator/api/observability/v1"
	internalobs "github.com/openshift/cluster-logging-operator/internal/api/observability"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var (
	globRE = regexp.MustCompile(`^[a-zA-Z0-9\*\-]*$`)
)

func ValidateApplication(spec obs.InputSpec) (conditions []metav1.Condition) {
	if spec.Type != obs.InputTypeApplication {
		return nil
	}

	if spec.Application == nil {
		return []metav1.Condition{
			internalobs.NewConditionFromPrefix(obs.ConditionTypeValidInputPrefix, spec.Name, false, obs.ReasonMissingSpec, fmt.Sprintf("%s has nil application spec", spec.Name)),
		}
	}
	var messages []string
	if spec.Application.Excludes != nil {
		for i, ex := range spec.Application.Excludes {
			messages = append(messages, validateNamespaceContainerSpec("excludes", i, ex)...)
		}
	}
	if spec.Application.Includes != nil {
		for i, in := range spec.Application.Includes {
			messages = append(messages, validateNamespaceContainerSpec("includes", i, in)...)
		}
	}
	if len(messages) > 0 {
		msg := strings.Join(messages, "; ")
		conditions = append(conditions, internalobs.NewConditionFromPrefix(obs.ConditionTypeValidInputPrefix, spec.Name, false, obs.ReasonValidationFailure, msg))
	} else {
		conditions = append(conditions, internalobs.NewConditionFromPrefix(obs.ConditionTypeValidInputPrefix, spec.Name, true, obs.ReasonValidationSuccess, fmt.Sprintf("input %q is valid", spec.Name)))
	}

	return conditions
}

func validateNamespaceContainerSpec(field string, index int, spec obs.NamespaceContainerSpec) []string {
	var messages []string
	prefix := fmt.Sprintf("%s[%d]", field, index)

	if spec.NamespaceSelector != nil {
		if spec.Namespace != "" {
			messages = append(messages, fmt.Sprintf("%s: namespace and namespaceSelector are mutually exclusive", prefix))
		}
		if _, err := metav1.LabelSelectorAsSelector(spec.NamespaceSelector); err != nil {
			messages = append(messages, fmt.Sprintf("%s.namespaceSelector: %v", prefix, err))
		}
	} else if !globRE.MatchString(spec.Namespace) {
		messages = append(messages, fmt.Sprintf("globs must match %q for: %s.namespace", globRE, prefix))
	}

	if !globRE.MatchString(spec.Container) {
		messages = append(messages, fmt.Sprintf("globs must match %q for: %s.container", globRE, prefix))
	}

	return messages
}
