package controller

import (
	"context"
	"errors"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
)

// AppReconciler reconciles an App object.
type AppReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	defaults *corev1.ResourceRequirements
}

// +kubebuilder:rbac:groups=apps.kubepilot.io,resources=apps,verbs=get;list;watch;create;update;delete
// +kubebuilder:rbac:groups=apps.kubepilot.io,resources=apps/status,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups="",resources=nodes;pods,verbs=get;list;watch

func (r *AppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	app := &appsv1alpha1.App{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !app.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	spec, err := normalizedSpec(app.Spec, r.defaults)
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	if err != nil {
		// An invalid edit can leave a previously deployed workload running.
		if getErr := r.Get(ctx, req.NamespacedName, dep); client.IgnoreNotFound(getErr) != nil {
			return ctrl.Result{}, getErr
		}
		if !metav1.IsControlledBy(dep, app) {
			dep.Status = appsv1.DeploymentStatus{}
		}
		return ctrl.Result{}, r.updateStatus(ctx, app, dep.Status, "Failed", err.Error())
	}

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		if err := r.setOwner(app, dep); err != nil {
			return err
		}
		configureDeployment(dep, app.Name, spec)
		return nil
	})
	if err != nil {
		return ctrl.Result{}, r.childError(ctx, app, dep, err)
	}

	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if err := r.setOwner(app, svc); err != nil {
			return err
		}
		labelApp(svc, app.Name)
		svc.Spec.Type = corev1.ServiceTypeClusterIP
		svc.Spec.Selector = map[string]string{instanceLabel: app.Name}
		svc.Spec.Ports = []corev1.ServicePort{{
			Port: spec.Port, TargetPort: intstr.FromInt32(spec.Port), Protocol: corev1.ProtocolTCP,
		}}
		return nil
	})
	if err != nil {
		return ctrl.Result{}, r.childError(ctx, app, dep, err)
	}

	phase, message := deploymentPhase(dep, spec.Replicas)
	if !svc.DeletionTimestamp.IsZero() || !dep.DeletionTimestamp.IsZero() {
		phase, message = "Pending", "Waiting for a terminating child to be replaced"
	}
	return ctrl.Result{}, r.updateStatus(ctx, app, dep.Status, phase, message)
}

var errChildNotOwned = errors.New("already exists outside this App's ownership")

func (r *AppReconciler) childError(ctx context.Context, app *appsv1alpha1.App, dep *appsv1.Deployment, err error) error {
	// Invalid desired state waits for a new App or child event. A foreign object
	// has no watch mapping to this App, so retry until its name becomes free.
	if apierrors.IsInvalid(err) {
		return r.updateStatus(ctx, app, dep.Status, "Failed", err.Error())
	}
	if errors.Is(err, errChildNotOwned) {
		status := dep.Status
		if !metav1.IsControlledBy(dep, app) {
			status = appsv1.DeploymentStatus{}
		}
		if statusErr := r.updateStatus(ctx, app, status, "Failed", err.Error()); statusErr != nil {
			return statusErr
		}
	}
	return err
}

func (r *AppReconciler) setOwner(app *appsv1alpha1.App, child client.Object) error {
	if child.GetResourceVersion() != "" && !metav1.IsControlledBy(child, app) {
		return fmt.Errorf("%T %s/%s %w", child, child.GetNamespace(), child.GetName(), errChildNotOwned)
	}
	return controllerutil.SetControllerReference(app, child, r.Scheme, controllerutil.WithBlockOwnerDeletion(false))
}

const instanceLabel = "app.kubernetes.io/instance"

func labelApp(obj metav1.Object, name string) {
	labels := obj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels[instanceLabel] = name
	obj.SetLabels(labels)
}

func configureDeployment(dep *appsv1.Deployment, name string, spec *appsv1alpha1.AppSpec) {
	labelApp(dep, name)
	labelApp(&dep.Spec.Template, name)
	dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{instanceLabel: name}}
	dep.Spec.Replicas = &spec.Replicas

	// Change only the App-managed fields, preserving API defaults and injected sidecars.
	pod := &dep.Spec.Template.Spec
	var container *corev1.Container
	for i := range pod.Containers {
		if pod.Containers[i].Name == "app" {
			container = &pod.Containers[i]
			break
		}
	}
	if container == nil {
		pod.Containers = append(pod.Containers, corev1.Container{Name: "app"})
		container = &pod.Containers[len(pod.Containers)-1]
	}
	container.Image = spec.Image
	container.Env = spec.Env
	container.Resources = spec.Resources
	container.Ports = []corev1.ContainerPort{{ContainerPort: spec.Port, Protocol: corev1.ProtocolTCP}}
}

func deploymentPhase(dep *appsv1.Deployment, desired int32) (string, string) {
	if dep.Status.ObservedGeneration == dep.Generation {
		for _, cond := range dep.Status.Conditions {
			if cond.Type == appsv1.DeploymentProgressing && cond.Status == corev1.ConditionFalse && cond.Reason == "ProgressDeadlineExceeded" {
				return "Failed", "Deployment exceeded its progress deadline"
			}
		}
	}
	switch ready := dep.Status.ReadyReplicas; {
	case ready == desired:
		return "Running", "Deployment has the desired number of ready replicas"
	case ready == 0:
		return "Pending", "Waiting for ready replicas"
	case ready > desired:
		return "Pending", "Waiting for surplus replicas to terminate"
	default:
		return "Degraded", fmt.Sprintf("%d of %d desired replicas are ready", ready, desired)
	}
}

func (r *AppReconciler) updateStatus(ctx context.Context, app *appsv1alpha1.App, dep appsv1.DeploymentStatus, phase, message string) error {
	status := app.Status.DeepCopy()
	status.Phase = phase
	status.ObservedGeneration = app.Generation
	status.DesiredReplicas = app.Spec.Replicas
	status.ReadyReplicas = dep.ReadyReplicas
	status.AvailableReplicas = dep.AvailableReplicas
	available := metav1.ConditionFalse
	if phase == "Running" {
		available = metav1.ConditionTrue
	}
	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type: "Available", Status: available, Reason: phase, Message: message, ObservedGeneration: app.Generation,
	})
	if equality.Semantic.DeepEqual(app.Status, *status) {
		return nil
	}
	app.Status = *status
	return r.Status().Update(ctx, app)
}

// SetupWithManager sets up the controller with the Manager.
func (r *AppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	defaults, err := configuredResourceDefaults()
	if err != nil {
		return err
	}
	r.defaults = defaults
	return ctrl.NewControllerManagedBy(mgr).
		For(&appsv1alpha1.App{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Named("app").
		Complete(r)
}
