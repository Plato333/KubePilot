package v1alpha1

import (
	"encoding/json"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestAppSpecJSONPreservesZeroReplicas(t *testing.T) {
	app := App{Spec: AppSpec{Image: "example/app:v1", Replicas: 0, Port: 8080}}

	data, err := json.Marshal(app)
	if err != nil {
		t.Fatalf("marshal App: %v", err)
	}

	var decoded App
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal App: %v", err)
	}
	if decoded.Spec.Replicas != 0 {
		t.Fatalf("replicas = %d, want 0", decoded.Spec.Replicas)
	}
}

func TestAppDeepCopyCopiesSpecAndStatus(t *testing.T) {
	app := &App{
		Spec: AppSpec{
			Image:    "example/app:v1",
			Replicas: 2,
			Port:     8080,
			Env: []corev1.EnvVar{{
				Name: "APP_SECRET",
				ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: "app-secret"},
					Key:                  "password",
				}},
			}},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")},
			},
		},
		Status: AppStatus{
			Phase:             "Running",
			DesiredReplicas:   2,
			ReadyReplicas:     2,
			AvailableReplicas: 2,
		},
	}

	copy := app.DeepCopy()
	copy.Spec.Env[0].ValueFrom.SecretKeyRef.Name = "changed-secret"
	copy.Spec.Resources.Requests[corev1.ResourceCPU] = resource.MustParse("200m")
	copy.Status.Phase = "Degraded"

	if app.Spec.Env[0].ValueFrom.SecretKeyRef.Name != "app-secret" {
		t.Fatal("mutating copied env changed the original App")
	}
	originalCPURequest := app.Spec.Resources.Requests[corev1.ResourceCPU]
	if got := originalCPURequest.String(); got != "100m" {
		t.Fatalf("original CPU request = %s, want 100m", got)
	}
	if app.Status.Phase != "Running" {
		t.Fatalf("original phase = %q, want Running", app.Status.Phase)
	}
}
