//go:build !windows

package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
)

var _ = Describe("App Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName      = "test-resource"
			resourceNamespace = "default"
		)

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}
		app := &appsv1alpha1.App{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind App")
			app = &appsv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: resourceName, Namespace: resourceNamespace},
				Spec:       appsv1alpha1.AppSpec{Image: "nginx:stable", Port: 8080, Replicas: 2},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
		})

		AfterEach(func() {
			resource := &appsv1alpha1.App{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance App")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			// envtest has no garbage collector.
			for _, child := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}} {
				child.SetName(resourceName)
				child.SetNamespace(resourceNamespace)
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, child))).To(Succeed())
			}
		})
		It("serves the namespaced App and its status subresource", func() {
			stored := &appsv1alpha1.App{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, stored)).To(Succeed())
			stored.Status.Conditions = []metav1.Condition{{
				Type: "Available", Status: metav1.ConditionUnknown,
				Reason: "Pending", Message: "Waiting for reconciliation",
				LastTransitionTime: metav1.Now(),
			}}
			Expect(k8sClient.Status().Update(ctx, stored)).To(Succeed())
			got := &appsv1alpha1.App{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, got)).To(Succeed())
			Expect(got.Status.Conditions).To(HaveLen(1))
			Expect(got.Status.Conditions[0].Reason).To(Equal("Pending"))
		})

		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &AppReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			dep := &appsv1.Deployment{}
			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, dep)).To(Succeed())
			Expect(k8sClient.Get(ctx, typeNamespacedName, svc)).To(Succeed())
			Expect(metav1.IsControlledBy(dep, app)).To(BeTrue())
			Expect(metav1.IsControlledBy(svc, app)).To(BeTrue())
			before := []string{dep.ResourceVersion, svc.ResourceVersion}
			_, err = controllerReconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Get(ctx, typeNamespacedName, dep)).To(Succeed())
			Expect(k8sClient.Get(ctx, typeNamespacedName, svc)).To(Succeed())
			Expect([]string{dep.ResourceVersion, svc.ResourceVersion}).To(Equal(before))
		})
	})
})
