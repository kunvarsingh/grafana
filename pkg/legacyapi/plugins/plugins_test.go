package plugins

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePath(t *testing.T) {
	tests := []struct {
		path string
		want Call
		ok   bool
	}{
		{"/api/plugins/my-app/health", Call{PluginID: "my-app", Subresource: Health}, true},
		{"/api/plugins/my-app/resources", Call{PluginID: "my-app", Subresource: Resources}, true},
		{"/api/plugins/my-app/resources/", Call{PluginID: "my-app", Subresource: Resources}, true},
		{"/api/plugins/my-app/resources/a/b", Call{PluginID: "my-app", Subresource: Resources, Path: "a/b"}, true},
		{"/api/plugins/my-app/health/extra", Call{}, false},
		{"/api/plugins/my-app/settings", Call{}, false},
		{"/api/plugins/my-app", Call{}, false},
		{"/api/plugins//health", Call{}, false},
		{"/api/plugins/../health", Call{}, false},
		{"/api/plugins/my-app/resources/a/../../../other", Call{}, false},
		{"/api/plugins/my-app/resources/./a", Call{}, false},
		{"/api/datasources/my-app/health", Call{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, ok := ParsePath(tt.path)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCallAPIPath(t *testing.T) {
	assert.Equal(t, "/apis/my-app/v0alpha1/namespaces/stacks-1/app/instance",
		SettingsPath("stacks-1", "my-app"))
	assert.Equal(t, "/apis/my-app/v0alpha1/namespaces/stacks-1/app/instance/health",
		Call{PluginID: "my-app", Subresource: Health}.APIPath("stacks-1"))
	assert.Equal(t, "/apis/my-app/v0alpha1/namespaces/default/app/instance/resources",
		Call{PluginID: "my-app", Subresource: Resources}.APIPath("default"))
	assert.Equal(t, "/apis/my-app/v0alpha1/namespaces/default/app/instance/resources/a/b",
		Call{PluginID: "my-app", Subresource: Resources, Path: "a/b"}.APIPath("default"))
}

const settingsPath = "/apis/my-app/v0alpha1/namespaces/default/app/instance"

// fakeAPI serves the settings of my-app, when enabled, and records the
// requests it gets.
type fakeAPI struct {
	enabled  bool
	health   func(w http.ResponseWriter)
	requests []*http.Request
	bodies   []string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.requests = append(f.requests, r)
	f.bodies = append(f.bodies, string(body))
	switch {
	case !f.enabled && strings.HasPrefix(r.URL.Path, settingsPath):
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"kind":"Status","message":"app.my-app \"instance\" not found","code":404}`))
	case r.URL.Path == settingsPath:
		_, _ = w.Write([]byte(`{"kind":"Settings"}`))
	case r.URL.Path == settingsPath+"/health":
		f.health(w)
	case strings.HasPrefix(r.URL.Path, settingsPath+"/resources"):
		w.Header().Set("X-Plugin", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("resource " + r.Method + " " + r.URL.Path + "?" + r.URL.RawQuery)) //nolint:gosec // the fake echoes the request it got
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func serve(t *testing.T, api *fakeAPI, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	call, ok := ParsePath(req.URL.Path)
	require.True(t, ok)
	rec := httptest.NewRecorder()
	(&Handler{API: api}).Serve(rec, req, "default", call)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func TestHandlerResources(t *testing.T) {
	t.Run("forwards the call to the resources subresource", func(t *testing.T) {
		api := &fakeAPI{enabled: true}
		req := httptest.NewRequest(http.MethodPost, "/api/plugins/my-app/resources/items/1?q=x", strings.NewReader("payload"))
		req.Header.Set("Accept-Encoding", "gzip")
		rec := serve(t, api, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "yes", rec.Header().Get("X-Plugin"))
		assert.Equal(t, "resource POST "+settingsPath+"/resources/items/1?q=x", rec.Body.String())

		require.Len(t, api.requests, 2)
		settings := api.requests[0]
		assert.Equal(t, http.MethodGet, settings.Method)
		assert.Equal(t, settingsPath, settings.URL.Path)
		assert.Empty(t, settings.Header.Get("Accept-Encoding"))
		assert.Empty(t, api.bodies[0])

		resource := api.requests[1]
		assert.Equal(t, settingsPath+"/resources/items/1?q=x", resource.RequestURI)
		assert.Equal(t, "gzip", resource.Header.Get("Accept-Encoding"), "the resource call is passed on as is")
		assert.Equal(t, "payload", api.bodies[1])
	})

	t.Run("answers 404 when the plugin has no settings", func(t *testing.T) {
		api := &fakeAPI{}
		rec := serve(t, api, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/resources/items", nil))

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, map[string]any{"message": "Plugin is not enabled"}, decode(t, rec))
		assert.Len(t, api.requests, 1, "the plugin is not called")
	})

	t.Run("passes on errors loading the settings", func(t *testing.T) {
		api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"kind":"Status","message":"app access denied","code":403}`))
		})
		rec := httptest.NewRecorder()
		(&Handler{API: api}).Serve(rec, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/resources", nil), "default",
			Call{PluginID: "my-app", Subresource: Resources})

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, map[string]any{"message": "app access denied"}, decode(t, rec))
	})

	t.Run("refuses invalid calls", func(t *testing.T) {
		api := &fakeAPI{enabled: true}
		rec := httptest.NewRecorder()
		(&Handler{API: api}).Serve(rec, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/resources", nil), "default",
			Call{PluginID: "my-app", Subresource: Resources, Path: "../../other"})

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, api.requests)
	})
}

func TestHandlerHealth(t *testing.T) {
	t.Run("answers in the legacy shape", func(t *testing.T) {
		api := &fakeAPI{enabled: true, health: func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"apiVersion":"my-app/v0alpha1","kind":"HealthCheckResult","status":"OK","code":1,"message":"all good","details":{"a":1}}`))
		}}
		rec := serve(t, api, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/health", nil))

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, map[string]any{"status": "OK", "message": "all good", "details": map[string]any{"a": float64(1)}}, decode(t, rec))
	})

	t.Run("answers 400 when the plugin is not healthy", func(t *testing.T) {
		api := &fakeAPI{enabled: true, health: func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"kind":"HealthCheckResult","status":"ERROR","code":2,"message":"broken"}`))
		}}
		rec := serve(t, api, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/health", nil))

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, map[string]any{"status": "ERROR", "message": "broken"}, decode(t, rec))
	})

	t.Run("passes on API errors", func(t *testing.T) {
		api := &fakeAPI{enabled: true, health: func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"kind":"Status","message":"plugin is not enabled","code":400}`))
		}}
		rec := serve(t, api, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/health", nil))

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, map[string]any{"message": "plugin is not enabled"}, decode(t, rec))
	})

	t.Run("refuses a response that is not a health check result", func(t *testing.T) {
		api := &fakeAPI{enabled: true, health: func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`not json`))
		}}
		rec := serve(t, api, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/health", nil))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("answers 404 when the plugin has no settings", func(t *testing.T) {
		rec := serve(t, &fakeAPI{}, httptest.NewRequest(http.MethodGet, "/api/plugins/my-app/health", nil))

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
