package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	appsv1alpha1 "kubepilot.io/kubepilot/api/v1alpha1"
	"kubepilot.io/kubepilot/internal/service"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestConsoleRoutes(t *testing.T) {
	router := NewRouter(nil, nil)
	for _, path := range []string{"/", "/ui"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}
			for _, marker := range []string{`<title>KubePilot 控制台</title>`, `id="nodes"`, `id="pods"`, `id="apps"`, `id="publish"`} {
				if !strings.Contains(response.Body.String(), marker) {
					t.Errorf("page missing %q", marker)
				}
			}
		})
	}
}

func TestAppRoutesValidationAndProbes(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1alpha1.AddToScheme(scheme)
	fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "api-0", Namespace: "demo"}}, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker-0", Namespace: "demo"}}).Build()
	router := NewRouter(service.New(fc), func() bool { return true })
	request := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		router.ServeHTTP(rec, req)
		return rec
	}
	created := request(http.MethodPost, "/api/v1/namespaces/demo/apps", `{"name":"web","image":"nginx","port":8080}`)
	if created.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, body=%s", created.Code, created.Body)
	}
	duplicate := request(http.MethodPost, "/api/v1/namespaces/demo/apps", `{"name":"web","image":"nginx","port":8080}`)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, body=%s", duplicate.Code, duplicate.Body)
	}
	var envelope Envelope
	if err := json.Unmarshal(created.Body.Bytes(), &envelope); err != nil || envelope.Code != 0 {
		t.Fatalf("create response = %s, %v", created.Body, err)
	}
	if got := request(http.MethodGet, "/api/v1/namespaces/demo/apps/web", ""); got.Code != http.StatusOK {
		t.Fatalf("get status = %d", got.Code)
	}
	if got := request(http.MethodGet, "/api/v1/namespaces/demo/apps/missing", ""); got.Code != http.StatusNotFound {
		t.Fatalf("missing get status = %d", got.Code)
	}
	if got := request(http.MethodPatch, "/api/v1/namespaces/demo/apps/web/scale", `{"replicas":3}`); got.Code != http.StatusOK {
		t.Fatalf("scale status = %d, body=%s", got.Code, got.Body)
	}
	if got := request(http.MethodGet, "/api/v1/namespaces/demo/pods?name=api", ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "api-0") || strings.Contains(got.Body.String(), "worker-0") {
		t.Fatalf("filtered pods = %d, %s", got.Code, got.Body)
	}
	if got := request(http.MethodPost, "/api/v1/namespaces/demo/apps", `{"name":"bad_name","image":"nginx","port":80}`); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid create status = %d", got.Code)
	}
	if got := request(http.MethodGet, "/readyz", ""); got.Code != http.StatusOK {
		t.Fatalf("ready status = %d", got.Code)
	}
	if got := request(http.MethodGet, "/healthz", ""); got.Code != http.StatusOK {
		t.Fatalf("health status = %d", got.Code)
	}
	if got := request(http.MethodDelete, "/api/v1/namespaces/demo/apps/web", ""); got.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body=%s", got.Code, got.Body)
	}
}

func TestReadinessAndErrorStatusMapping(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = appsv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	router := NewRouter(service.New(fake.NewClientBuilder().WithScheme(scheme).Build()), func() bool { return false })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready status=%d", rec.Code)
	}
	cases := []struct {
		err  error
		want int
	}{{apierrors.NewNotFound(schema.GroupResource{Group: "apps.kubepilot.io", Resource: "apps"}, "missing"), 404}, {apierrors.NewAlreadyExists(schema.GroupResource{Group: "apps.kubepilot.io", Resource: "apps"}, "existing"), 409}, {apierrors.NewServiceUnavailable("offline"), 503}, {errors.New("unexpected"), 500}}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		writeError(ctx, tc.err)
		if rec.Code != tc.want {
			t.Errorf("writeError(%v) status=%d, want %d", tc.err, rec.Code, tc.want)
		}
	}
}
