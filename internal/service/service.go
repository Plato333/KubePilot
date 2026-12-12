package service

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Service struct{ client client.Client }

func New(c client.Client) *Service { return &Service{client: c} }

func (s *Service) Nodes(ctx context.Context) ([]corev1.Node, error) {
	list := &corev1.NodeList{}
	if err := s.client.List(ctx, list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (s *Service) Pods(ctx context.Context, namespace, name string) ([]corev1.Pod, error) {
	list := &corev1.PodList{}
	if err := s.client.List(ctx, list, client.InNamespace(namespace)); err != nil {
		return nil, err
	}
	if name == "" {
		return list.Items, nil
	}
	items := make([]corev1.Pod, 0, len(list.Items))
	for _, pod := range list.Items {
		if strings.Contains(pod.Name, name) {
			items = append(items, pod)
		}
	}
	return items, nil
}

func (s *Service) CreateApp(ctx context.Context, app *appsv1alpha1.App) error {
	return s.client.Create(ctx, app)
}

func (s *Service) ListApps(ctx context.Context, namespace string) ([]appsv1alpha1.App, error) {
	list := &appsv1alpha1.AppList{}
	if err := s.client.List(ctx, list, client.InNamespace(namespace)); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (s *Service) GetApp(ctx context.Context, namespace, name string) (*appsv1alpha1.App, error) {
	app := &appsv1alpha1.App{}
	if err := s.client.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, app); err != nil {
		return nil, err
	}
	return app, nil
}

func (s *Service) ScaleApp(ctx context.Context, namespace, name string, replicas int32) (*appsv1alpha1.App, error) {
	app, err := s.GetApp(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	app.Spec.Replicas = replicas
	if err := s.client.Update(ctx, app); err != nil {
		return nil, fmt.Errorf("update App replicas: %w", err)
	}
	return app, nil
}

func (s *Service) DeleteApp(ctx context.Context, namespace, name string) error {
	app := &appsv1alpha1.App{}
	app.Namespace, app.Name = namespace, name
	return s.client.Delete(ctx, app)
}
