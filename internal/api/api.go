package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
)

type AppService interface {
	Nodes(context.Context) ([]corev1.Node, error)
	Pods(context.Context, string, string) ([]corev1.Pod, error)
	CreateApp(context.Context, *appsv1alpha1.App) error
	ListApps(context.Context, string) ([]appsv1alpha1.App, error)
	GetApp(context.Context, string, string) (*appsv1alpha1.App, error)
	ScaleApp(context.Context, string, string, int32) (*appsv1alpha1.App, error)
	DeleteApp(context.Context, string, string) error
}

type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}
type CreateAppRequest struct {
	Name      string                      `json:"name"`
	Image     string                      `json:"image"`
	Replicas  *int32                      `json:"replicas,omitempty"`
	Port      int32                       `json:"port"`
	Env       []corev1.EnvVar             `json:"env,omitempty"`
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
}
type ScaleRequest struct {
	Replicas *int32 `json:"replicas"`
}
type NodeDTO struct {
	Name              string              `json:"name"`
	Status            string              `json:"status"`
	CreatedAt         string              `json:"createdAt"`
	KubernetesVersion string              `json:"kubernetesVersion"`
	Capacity          corev1.ResourceList `json:"capacity"`
	Allocatable       corev1.ResourceList `json:"allocatable"`
}
type PodDTO struct {
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	PodIP        string `json:"podIP"`
	NodeName     string `json:"nodeName"`
	Status       string `json:"status"`
	RestartCount int32  `json:"restartCount"`
	CreatedAt    string `json:"createdAt"`
}
type AppDTO struct {
	Name              string                      `json:"name"`
	Namespace         string                      `json:"namespace"`
	Image             string                      `json:"image"`
	Replicas          int32                       `json:"replicas"`
	ReadyReplicas     int32                       `json:"readyReplicas"`
	AvailableReplicas int32                       `json:"availableReplicas"`
	Port              int32                       `json:"port"`
	Env               []corev1.EnvVar             `json:"env,omitempty"`
	Resources         corev1.ResourceRequirements `json:"resources,omitempty"`
	Phase             string                      `json:"phase,omitempty"`
	Conditions        any                         `json:"conditions,omitempty"`
	DeploymentName    string                      `json:"deploymentName"`
	ServiceName       string                      `json:"serviceName"`
	LastMessage       string                      `json:"lastMessage,omitempty"`
	CreatedAt         string                      `json:"createdAt"`
}

type Handler struct {
	service AppService
	ready   func() bool
}

func NewRouter(s AppService, ready func() bool) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	h := &Handler{service: s, ready: ready}
	r.GET("/healthz", func(c *gin.Context) { success(c, http.StatusOK, "healthy", gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if ready == nil || !ready() {
			failure(c, http.StatusServiceUnavailable, "manager cache is not ready")
			return
		}
		success(c, http.StatusOK, "ready", gin.H{"status": "ok"})
	})
	v1 := r.Group("/api/v1")
	v1.GET("/nodes", h.nodes)
	v1.GET("/namespaces/:namespace/pods", h.pods)
	apps := v1.Group("/namespaces/:namespace/apps")
	apps.POST("", h.createApp)
	apps.GET("", h.listApps)
	apps.GET("/:name", h.getApp)
	apps.PATCH("/:name/scale", h.scaleApp)
	apps.DELETE("/:name", h.deleteApp)
	return r
}

func (h *Handler) nodes(c *gin.Context) {
	items, err := h.service.Nodes(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]NodeDTO, 0, len(items))
	for _, n := range items {
		status := "NotReady"
		for _, condition := range n.Status.Conditions {
			if condition.Type == corev1.NodeReady && condition.Status == corev1.ConditionTrue {
				status = "Ready"
				break
			}
		}
		out = append(out, NodeDTO{n.Name, status, n.CreationTimestamp.UTC().Format("2006-01-02T15:04:05Z07:00"), n.Status.NodeInfo.KubeletVersion, n.Status.Capacity, n.Status.Allocatable})
	}
	success(c, 200, "success", out)
}
func (h *Handler) pods(c *gin.Context) {
	if !validNamespace(c) {
		return
	}
	items, err := h.service.Pods(c.Request.Context(), c.Param("namespace"), c.Query("name"))
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]PodDTO, 0, len(items))
	for _, p := range items {
		var restarts int32
		for _, cs := range p.Status.ContainerStatuses {
			restarts += cs.RestartCount
		}
		out = append(out, PodDTO{p.Name, p.Namespace, p.Status.PodIP, p.Spec.NodeName, string(p.Status.Phase), restarts, p.CreationTimestamp.UTC().Format("2006-01-02T15:04:05Z07:00")})
	}
	success(c, 200, "success", out)
}
func (h *Handler) createApp(c *gin.Context) {
	if !validNamespace(c) {
		return
	}
	var req CreateAppRequest
	if !decode(c, &req) {
		return
	}
	if errs := validation.IsDNS1123Subdomain(req.Name); len(errs) > 0 {
		failure(c, 400, "invalid app name: "+strings.Join(errs, ", "))
		return
	}
	if strings.TrimSpace(req.Image) == "" || req.Port < 1 || req.Port > 65535 || req.Replicas != nil && *req.Replicas < 0 {
		failure(c, 400, "image, port, replicas, or name is invalid")
		return
	}
	replicas := int32(1)
	if req.Replicas != nil {
		replicas = *req.Replicas
	}
	for _, env := range req.Env {
		if strings.TrimSpace(env.Name) == "" {
			failure(c, 400, "environment variable name is required")
			return
		}
	}
	if err := validateResources(req.Resources); err != nil {
		failure(c, 400, err.Error())
		return
	}
	app := &appsv1alpha1.App{}
	app.Name = req.Name
	app.Namespace = c.Param("namespace")
	app.Spec = appsv1alpha1.AppSpec{Image: req.Image, Replicas: replicas, Port: req.Port, Env: req.Env, Resources: req.Resources}
	if err := h.service.CreateApp(c.Request.Context(), app); err != nil {
		writeError(c, err)
		return
	}
	success(c, 202, "App accepted", toAppDTO(app))
}
func (h *Handler) listApps(c *gin.Context) {
	if !validNamespace(c) {
		return
	}
	items, err := h.service.ListApps(c.Request.Context(), c.Param("namespace"))
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]AppDTO, 0, len(items))
	for i := range items {
		out = append(out, toAppDTO(&items[i]))
	}
	success(c, 200, "success", out)
}
func (h *Handler) getApp(c *gin.Context) {
	if !validAppPath(c) {
		return
	}
	app, err := h.service.GetApp(c.Request.Context(), c.Param("namespace"), c.Param("name"))
	if err != nil {
		writeError(c, err)
		return
	}
	success(c, 200, "success", toAppDTO(app))
}
func (h *Handler) scaleApp(c *gin.Context) {
	if !validAppPath(c) {
		return
	}
	var req ScaleRequest
	if !decode(c, &req) {
		return
	}
	if req.Replicas == nil || *req.Replicas < 0 {
		failure(c, 400, "replicas must be a non-negative integer")
		return
	}
	app, err := h.service.ScaleApp(c.Request.Context(), c.Param("namespace"), c.Param("name"), *req.Replicas)
	if err != nil {
		writeError(c, err)
		return
	}
	success(c, 200, "success", toAppDTO(app))
}
func (h *Handler) deleteApp(c *gin.Context) {
	if !validAppPath(c) {
		return
	}
	if err := h.service.DeleteApp(c.Request.Context(), c.Param("namespace"), c.Param("name")); err != nil {
		writeError(c, err)
		return
	}
	success(c, 200, "success", gin.H{"name": c.Param("name"), "namespace": c.Param("namespace")})
}
func toAppDTO(a *appsv1alpha1.App) AppDTO {
	message := ""
	for i := len(a.Status.Conditions) - 1; i >= 0; i-- {
		if a.Status.Conditions[i].Message != "" {
			message = a.Status.Conditions[i].Message
			break
		}
	}
	conditions := append([]metav1.Condition(nil), a.Status.Conditions...)
	return AppDTO{a.Name, a.Namespace, a.Spec.Image, a.Spec.Replicas, a.Status.ReadyReplicas, a.Status.AvailableReplicas, a.Spec.Port, a.Spec.Env, a.Spec.Resources, a.Status.Phase, conditions, a.Name, a.Name, message, a.CreationTimestamp.UTC().Format("2006-01-02T15:04:05Z07:00")}
}
func validNamespace(c *gin.Context) bool {
	if len(validation.IsDNS1123Label(c.Param("namespace"))) > 0 {
		failure(c, 400, "invalid namespace")
		return false
	}
	return true
}
func validAppPath(c *gin.Context) bool { return validNamespace(c) && validAppName(c) }
func validAppName(c *gin.Context) bool {
	if len(validation.IsDNS1123Subdomain(c.Param("name"))) > 0 {
		failure(c, 400, "invalid app name")
		return false
	}
	return true
}
func decode(c *gin.Context, dest any) bool {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		failure(c, 400, "invalid JSON request: "+err.Error())
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		failure(c, 400, "request must contain a single JSON object")
		return false
	}
	return true
}
func validateResources(r corev1.ResourceRequirements) error {
	for resourceName, request := range r.Requests {
		if quantity, ok := r.Limits[resourceName]; ok && quantity.Cmp(request) < 0 {
			return errors.New("resource limits must not be lower than requests")
		}
	}
	for resourceName, quantity := range r.Requests {
		if _, err := resource.ParseQuantity(quantity.String()); err != nil || resourceName == "" {
			return errors.New("invalid resource requests")
		}
	}
	for resourceName, quantity := range r.Limits {
		if _, err := resource.ParseQuantity(quantity.String()); err != nil || resourceName == "" {
			return errors.New("invalid resource limits")
		}
	}
	return nil
}
func success(c *gin.Context, status int, message string, data any) {
	c.JSON(status, Envelope{Code: 0, Message: message, Data: data})
}
func failure(c *gin.Context, status int, message string) {
	c.JSON(status, Envelope{Code: status, Message: message, Data: nil})
}
func writeError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case apierrors.IsNotFound(err):
		status = http.StatusNotFound
	case apierrors.IsAlreadyExists(err), apierrors.IsConflict(err):
		status = http.StatusConflict
	case apierrors.IsTimeout(err), apierrors.IsServerTimeout(err), apierrors.IsServiceUnavailable(err), apierrors.IsTooManyRequests(err):
		status = http.StatusServiceUnavailable
	default:
		var netErr net.Error
		if errors.As(err, &netErr) {
			status = http.StatusServiceUnavailable
		}
	}
	failure(c, status, err.Error())
}
