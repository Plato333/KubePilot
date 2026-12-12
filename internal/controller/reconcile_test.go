package controller

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
)

type fixture struct {
	*AppReconciler
	request ctrl.Request
}

func newFixture(t *testing.T, interceptors ...interceptor.Funcs) fixture {
	t.Helper()
	g := NewWithT(t)
	scheme := runtime.NewScheme()
	g.Expect(appsv1.AddToScheme(scheme)).To(Succeed())
	g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
	g.Expect(appsv1alpha1.AddToScheme(scheme)).To(Succeed())

	app := &appsv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "feed", Namespace: "demo", UID: "app-uid", Generation: 1},
		Spec: appsv1alpha1.AppSpec{
			Image: "feed:v1", Port: 8080, Replicas: 2,
			Env: []corev1.EnvVar{{Name: "PASSWORD", ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "feed-secret"}, Key: "password"},
			}}},
		},
	}
	builder := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appsv1alpha1.App{}, &appsv1.Deployment{})
	for _, funcs := range interceptors {
		builder.WithInterceptorFuncs(funcs)
	}
	return fixture{&AppReconciler{Client: builder.Build(), Scheme: scheme}, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(app)}}
}

func (f fixture) reconcile(t *testing.T) {
	t.Helper()
	result, err := f.Reconcile(t.Context(), f.request)
	g := NewWithT(t)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(result).To(Equal(ctrl.Result{}))
}

func (f fixture) get(t *testing.T, obj client.Object) {
	t.Helper()
	NewWithT(t).Expect(f.Get(t.Context(), f.request.NamespacedName, obj)).To(Succeed())
}

func TestCreateAndRepeat(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	f.reconcile(t)
	app, dep, svc := &appsv1alpha1.App{}, &appsv1.Deployment{}, &corev1.Service{}
	f.get(t, app)
	f.get(t, dep)
	f.get(t, svc)
	g.Expect(metav1.IsControlledBy(dep, app)).To(BeTrue())
	g.Expect(metav1.IsControlledBy(svc, app)).To(BeTrue())
	g.Expect(dep.Spec.Replicas).To(HaveValue(Equal(int32(2))))
	g.Expect(dep.Spec.Template.Spec.Containers).To(HaveLen(1))
	c := dep.Spec.Template.Spec.Containers[0]
	g.Expect(c.Image).To(Equal(app.Spec.Image))
	g.Expect(c.Env).To(Equal(app.Spec.Env))
	g.Expect(c.Ports).To(ConsistOf(corev1.ContainerPort{ContainerPort: 8080, Protocol: corev1.ProtocolTCP}))
	g.Expect(c.Resources.Requests.Cpu().String()).To(Equal("100m"))
	g.Expect(c.Resources.Requests.Memory().String()).To(Equal("128Mi"))
	g.Expect(c.Resources.Limits.Cpu().String()).To(Equal("500m"))
	g.Expect(c.Resources.Limits.Memory().String()).To(Equal("512Mi"))
	g.Expect(app.Spec.Resources).To(Equal(corev1.ResourceRequirements{}))
	g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeClusterIP))
	g.Expect(svc.Spec.Selector).To(Equal(dep.Spec.Template.Labels))
	g.Expect(dep.Spec.Selector.MatchLabels).To(Equal(svc.Spec.Selector))
	g.Expect(svc.Spec.Ports).To(ConsistOf(corev1.ServicePort{Port: 8080, TargetPort: intstr.FromInt32(8080), Protocol: corev1.ProtocolTCP}))
	g.Expect(app.Status.Phase).To(Equal("Pending"))
	g.Expect(app.Status.ObservedGeneration).To(Equal(app.Generation))

	// Simulate defaults and allocations that the fake client does not supply.
	dep.Spec.Template.Spec.Containers[0].ImagePullPolicy = corev1.PullIfNotPresent
	g.Expect(f.Update(t.Context(), dep)).To(Succeed())
	svc.Spec.ClusterIP = "10.0.0.17"
	svc.Spec.ClusterIPs = []string{svc.Spec.ClusterIP}
	svc.Spec.IPFamilies = []corev1.IPFamily{corev1.IPv4Protocol}
	g.Expect(f.Update(t.Context(), svc)).To(Succeed())
	versions := []string{app.ResourceVersion, dep.ResourceVersion, svc.ResourceVersion}
	f.reconcile(t)
	f.get(t, app)
	f.get(t, dep)
	f.get(t, svc)
	g.Expect([]string{app.ResourceVersion, dep.ResourceVersion, svc.ResourceVersion}).To(Equal(versions))
}

func TestUpdateConfigurationAndRepairDrift(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	f.reconcile(t)
	app, dep, svc := &appsv1alpha1.App{}, &appsv1.Deployment{}, &corev1.Service{}
	f.get(t, app)
	app.Spec.Image, app.Spec.Port, app.Spec.Replicas = "feed:v2", 9090, 4
	app.Spec.Env = []corev1.EnvVar{{Name: "STAGE", Value: "test"}}
	app.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("250m")}
	app.Generation++
	g.Expect(f.Update(t.Context(), app)).To(Succeed())
	f.get(t, svc)
	svc.Spec.ClusterIP = "10.0.0.17"
	svc.Spec.ClusterIPs = []string{"10.0.0.17", "fd00::17"}
	svc.Spec.IPFamilies = []corev1.IPFamily{corev1.IPv4Protocol, corev1.IPv6Protocol}
	svc.Spec.Selector = map[string]string{"wrong": "selector"}
	g.Expect(f.Update(t.Context(), svc)).To(Succeed())
	f.reconcile(t)
	f.get(t, dep)
	f.get(t, svc)
	c := dep.Spec.Template.Spec.Containers[0]
	g.Expect(c.Image).To(Equal("feed:v2"))
	g.Expect(c.Ports[0].ContainerPort).To(Equal(int32(9090)))
	g.Expect(c.Env).To(Equal(app.Spec.Env))
	g.Expect(dep.Spec.Replicas).To(HaveValue(Equal(int32(4))))
	g.Expect(c.Resources.Requests.Cpu().String()).To(Equal("250m"))
	g.Expect(c.Resources.Limits.Cpu().String()).To(Equal("500m"))
	g.Expect(c.Resources.Requests.Memory().String()).To(Equal("128Mi"))
	g.Expect(svc.Spec.ClusterIP).To(Equal("10.0.0.17"))
	g.Expect(svc.Spec.ClusterIPs).To(Equal([]string{"10.0.0.17", "fd00::17"}))
	g.Expect(svc.Spec.IPFamilies).To(HaveLen(2))
	g.Expect(svc.Spec.Ports[0].Port).To(Equal(int32(9090)))
	g.Expect(svc.Spec.Ports[0].TargetPort).To(Equal(intstr.FromInt32(9090)))
	g.Expect(svc.Spec.Selector).To(Equal(dep.Spec.Template.Labels))
	f.get(t, app)
	g.Expect(app.Status.ObservedGeneration).To(Equal(int64(2)))
	g.Expect(app.Status.DesiredReplicas).To(Equal(int32(4)))
	dep.Spec.Template.Spec.Containers[0].Image = "unwanted"
	g.Expect(f.Update(t.Context(), dep)).To(Succeed())
	f.reconcile(t)
	f.get(t, dep)
	g.Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("feed:v2"))
}

func TestRecreateDeletedChildrenAndIgnoreDeletedApp(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	f.reconcile(t)
	app := &appsv1alpha1.App{}
	f.get(t, app)
	for _, child := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}} {
		f.get(t, child)
		g.Expect(f.Delete(t.Context(), child)).To(Succeed())
		f.reconcile(t)
		f.get(t, child)
		g.Expect(metav1.IsControlledBy(child, app)).To(BeTrue())
	}
	g.Expect(f.Delete(t.Context(), app)).To(Succeed())
	f.reconcile(t)
}

func TestStatusFollowsDeployment(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	f.reconcile(t)
	for _, tc := range []struct {
		desired, ready, available int32
		deadline                  bool
		phase                     string
	}{
		{2, 1, 0, false, "Degraded"},
		{2, 2, 1, false, "Running"},
		{2, 0, 0, false, "Pending"},
		{2, 0, 0, true, "Failed"},
		{0, 1, 1, false, "Pending"},
		{0, 0, 0, false, "Running"},
	} {
		app, dep := &appsv1alpha1.App{}, &appsv1.Deployment{}
		f.get(t, app)
		if app.Spec.Replicas != tc.desired {
			app.Spec.Replicas = tc.desired
			app.Generation++
			g.Expect(f.Update(t.Context(), app)).To(Succeed())
		}
		f.get(t, dep)
		dep.Status = appsv1.DeploymentStatus{ReadyReplicas: tc.ready, AvailableReplicas: tc.available, ObservedGeneration: dep.Generation}
		if tc.deadline {
			dep.Status.Conditions = []appsv1.DeploymentCondition{{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded"}}
		}
		g.Expect(f.Status().Update(t.Context(), dep)).To(Succeed())
		f.reconcile(t)
		f.get(t, app)
		g.Expect(app.Status.Phase).To(Equal(tc.phase))
		g.Expect(app.Status.ObservedGeneration).To(Equal(app.Generation))
		g.Expect(app.Status.ReadyReplicas).To(Equal(tc.ready))
		g.Expect(app.Status.AvailableReplicas).To(Equal(tc.available))
		g.Expect(app.Status.Conditions).To(HaveLen(1))
		g.Expect(app.Status.Conditions[0].Reason).To(Equal(tc.phase))
	}
}

func TestInvalidResourcesAndRecovery(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	app := &appsv1alpha1.App{}
	f.get(t, app)
	app.Spec.Resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")}
	g.Expect(f.Update(t.Context(), app)).To(Succeed())
	f.reconcile(t)
	f.get(t, app)
	g.Expect(app.Status.Phase).To(Equal("Failed"))
	g.Expect(app.Status.Conditions[0].Message).To(ContainSubstring("memory"))
	g.Expect(app.Status.ObservedGeneration).To(Equal(app.Generation))
	for _, child := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}} {
		g.Expect(apierrors.IsNotFound(f.Get(t.Context(), f.request.NamespacedName, child))).To(BeTrue())
	}
	version := app.ResourceVersion
	f.reconcile(t)
	f.get(t, app)
	g.Expect(app.ResourceVersion).To(Equal(version))
	app.Generation++
	app.Spec.Resources.Limits = nil
	g.Expect(f.Update(t.Context(), app)).To(Succeed())
	f.reconcile(t)
	f.get(t, app)
	g.Expect(app.Status.Phase).To(Equal("Pending"))
	f.get(t, &appsv1.Deployment{})
	f.get(t, &corev1.Service{})
}

func TestConfiguredResourceDefaults(t *testing.T) {
	g := NewWithT(t)
	t.Setenv("DEFAULT_CPU_REQUEST", "200m")
	t.Setenv("DEFAULT_CPU_LIMIT", "750m")
	t.Setenv("DEFAULT_MEMORY_REQUEST", "256Mi")
	t.Setenv("DEFAULT_MEMORY_LIMIT", "1Gi")
	f := newFixture(t)
	defaults, err := configuredResourceDefaults()
	g.Expect(err).NotTo(HaveOccurred())
	f.defaults = defaults
	f.reconcile(t)
	dep := &appsv1.Deployment{}
	f.get(t, dep)
	res := dep.Spec.Template.Spec.Containers[0].Resources
	g.Expect(res.Requests.Cpu().String()).To(Equal("200m"))
	g.Expect(res.Limits.Cpu().String()).To(Equal("750m"))
	g.Expect(res.Requests.Memory().String()).To(Equal("256Mi"))
	g.Expect(res.Limits.Memory().String()).To(Equal("1Gi"))
	t.Setenv("DEFAULT_CPU_LIMIT", "50m")
	_, err = configuredResourceDefaults()
	g.Expect(err).To(MatchError(ContainSubstring("lower than request")))
	t.Setenv("DEFAULT_CPU_LIMIT", "invalid")
	_, err = configuredResourceDefaults()
	g.Expect(err).To(MatchError(ContainSubstring("DEFAULT_CPU_LIMIT")))
}

func TestRetryAfterServiceCreateFails(t *testing.T) {
	g := NewWithT(t)
	failNext := true
	f := newFixture(t, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
		if _, isService := obj.(*corev1.Service); isService && failNext {
			failNext = false
			return apierrors.NewServiceUnavailable("test interruption")
		}
		return c.Create(ctx, obj, opts...)
	}})
	_, err := f.Reconcile(t.Context(), f.request)
	g.Expect(apierrors.IsServiceUnavailable(err)).To(BeTrue())
	dep := &appsv1.Deployment{}
	f.get(t, dep)
	version := dep.ResourceVersion
	f.reconcile(t)
	f.get(t, dep)
	g.Expect(dep.ResourceVersion).To(Equal(version))
	f.get(t, &corev1.Service{})
	app := &appsv1alpha1.App{}
	f.get(t, app)
	g.Expect(app.Status.Phase).To(Equal("Pending"))
}

func TestForeignServiceIsPreserved(t *testing.T) {
	g := NewWithT(t)
	f := newFixture(t)
	foreign := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: f.request.Name, Namespace: f.request.Namespace}}
	g.Expect(f.Create(t.Context(), foreign)).To(Succeed())
	version := foreign.ResourceVersion
	_, err := f.Reconcile(t.Context(), f.request)
	g.Expect(err).To(MatchError(ContainSubstring("ownership")))
	f.get(t, foreign)
	g.Expect(foreign.ResourceVersion).To(Equal(version))
	app := &appsv1alpha1.App{}
	f.get(t, app)
	g.Expect(app.Status.Phase).To(Equal("Failed"))
	g.Expect(f.Delete(t.Context(), foreign)).To(Succeed())
	f.reconcile(t)
	svc := &corev1.Service{}
	f.get(t, svc)
	g.Expect(metav1.IsControlledBy(svc, app)).To(BeTrue())
}
