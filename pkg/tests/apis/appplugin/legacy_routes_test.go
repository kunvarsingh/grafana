package appplugin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/apiserver/rest"
	"github.com/grafana/grafana/pkg/tests/apis"
	"github.com/grafana/grafana/pkg/util/testutil"
)

// With the settings API, the legacy health and resources endpoints of an app
// plugin load its settings from the API. In unified-only storage the legacy
// settings table stays empty, so only the API knows the app is enabled.
func TestIntegrationAppPluginLegacyRoutes(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	helper := setupHelperWithPlugin(t, rest.Mode5, testAppSetup{noBackend: true})
	legacyRequest := func(path string) apis.K8sResponse[map[string]any] {
		t.Helper()
		return apis.DoRequest(helper, apis.RequestParams{User: helper.Org1.Admin, Path: "/api/plugins/" + testAppID + path}, &map[string]any{})
	}

	for _, path := range []string{"/health", "/resources", "/resources/items"} {
		rsp := legacyRequest(path)
		require.Equal(t, http.StatusNotFound, rsp.Response.StatusCode, path)
		require.Equal(t, "Plugin is not enabled", (*rsp.Result)["message"], path)
	}

	enableTestApp(t, helper)

	// The app is loaded without its backend, so each call fails at the plugin,
	// past the settings the legacy table does not have.
	rsp := legacyRequest("/health")
	require.Equal(t, http.StatusInternalServerError, rsp.Response.StatusCode, string(rsp.Body))
	require.Equal(t, map[string]any{"message": "Plugin unavailable"}, *rsp.Result)
	for _, path := range []string{"/resources", "/resources/items"} {
		rsp := legacyRequest(path)
		require.Equal(t, http.StatusInternalServerError, rsp.Response.StatusCode, "%s: %s", path, rsp.Body)
		require.Equal(t, "An error occurred within the plugin", (*rsp.Result)["message"], path)
	}
}
