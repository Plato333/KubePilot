package service

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestAppOperationsAndResourceQueries(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appsv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "api-0", Namespace: "demo"}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker-0", Namespace: "demo"}},
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1"}},
	).Build()
	svc := New(client)
	ctx := context.Background()

	if nodes, err := svc.Nodes(ctx); err != nil || len(nodes) != 1 {
		t.Fatalf("Nodes() = %d, %v", len(nodes), err)
	}
	if pods, err := svc.Pods(ctx, "demo", "api"); err != nil || len(pods) != 1 || pods[0].Name != "api-0" {
		t.Fatalf("Pods() = %#v, %v", pods, err)
	}
	app := &appsv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "demo-app", Namespace: "demo"}, Spec: appsv1alpha1.AppSpec{Image: "nginx", Replicas: 1, Port: 80}}
	if err := svc.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if items, err := svc.ListApps(ctx, "demo"); err != nil || len(items) != 1 {
		t.Fatalf("ListApps() = %d, %v", len(items), err)
	}
	if updated, err := svc.ScaleApp(ctx, "demo", "demo-app", 4); err != nil || updated.Spec.Replicas != 4 {
		t.Fatalf("ScaleApp() = %#v, %v", updated, err)
	}
	if _, err := svc.GetApp(ctx, "demo", "demo-app"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteApp(ctx, "demo", "demo-app"); err != nil {
		t.Fatal(err)
	}
}
