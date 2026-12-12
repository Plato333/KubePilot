package controller

import (
	"fmt"
	"os"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/sets"

	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
)

var standardDefaults = corev1.ResourceRequirements{
	Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("128Mi")},
	Limits:   corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m"), corev1.ResourceMemory: resource.MustParse("512Mi")},
}

func configuredResourceDefaults() (*corev1.ResourceRequirements, error) {
	defaults := standardDefaults.DeepCopy()
	for _, setting := range []struct {
		env  string
		list corev1.ResourceList
		name corev1.ResourceName
	}{
		{"DEFAULT_CPU_REQUEST", defaults.Requests, corev1.ResourceCPU},
		{"DEFAULT_MEMORY_REQUEST", defaults.Requests, corev1.ResourceMemory},
		{"DEFAULT_CPU_LIMIT", defaults.Limits, corev1.ResourceCPU},
		{"DEFAULT_MEMORY_LIMIT", defaults.Limits, corev1.ResourceMemory},
	} {
		if raw, ok := os.LookupEnv(setting.env); ok {
			q, err := resource.ParseQuantity(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", setting.env, err)
			}
			setting.list[setting.name] = q
		}
	}
	return defaults, validateResources(defaults)
}

func normalizedSpec(original appsv1alpha1.AppSpec, defaults *corev1.ResourceRequirements) (*appsv1alpha1.AppSpec, error) {
	spec := original.DeepCopy()
	switch {
	case strings.TrimSpace(spec.Image) == "":
		return nil, fmt.Errorf("image is required")
	case spec.Port < 1 || spec.Port > 65535:
		return nil, fmt.Errorf("port must be between 1 and 65535")
	case spec.Replicas < 0:
		return nil, fmt.Errorf("replicas must be non-negative")
	}
	for i := range spec.Env {
		env := &spec.Env[i]
		if strings.TrimSpace(env.Name) == "" {
			return nil, fmt.Errorf("env[%d].name is required", i)
		}
		// Match the Pod API default so reading back a fieldRef does not trigger an update.
		if source := env.ValueFrom; source != nil && source.FieldRef != nil && source.FieldRef.APIVersion == "" {
			source.FieldRef.APIVersion = "v1"
		}
	}
	if defaults == nil {
		defaults = &standardDefaults
	}
	spec.Resources.Requests = fillDefaults(spec.Resources.Requests, defaults.Requests)
	spec.Resources.Limits = fillDefaults(spec.Resources.Limits, defaults.Limits)
	return spec, validateResources(&spec.Resources)
}

func fillDefaults(values, defaults corev1.ResourceList) corev1.ResourceList {
	if values == nil {
		return defaults.DeepCopy()
	}
	for name, quantity := range defaults {
		if _, ok := values[name]; !ok {
			values[name] = quantity.DeepCopy()
		}
	}
	return values
}

func validateResources(resources *corev1.ResourceRequirements) error {
	names := sets.KeySet(resources.Requests).Union(sets.KeySet(resources.Limits))
	for _, name := range sets.List(names) {
		request := resources.Requests[name]
		limit, limited := resources.Limits[name]
		if request.Sign() < 0 || limit.Sign() < 0 {
			return fmt.Errorf("%s request and limit must be non-negative", name)
		}
		if limited && limit.Cmp(request) < 0 {
			return fmt.Errorf("%s limit %s is lower than request %s", name, limit.String(), request.String())
		}
	}
	return nil
}
