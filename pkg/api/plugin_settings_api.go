package api

import (
	"context"
	"net/http"

	"github.com/open-feature/go-sdk/openfeature"

	legacyplugins "github.com/grafana/grafana/pkg/legacyapi/plugins"
	contextmodel "github.com/grafana/grafana/pkg/services/contexthandler/model"
	"github.com/grafana/grafana/pkg/services/featuremgmt"
	"github.com/grafana/grafana/pkg/web"
)

// appSettingsAPIHandler serves the legacy health or resources endpoint of an
// app plugin from the app settings API, when that API serves app plugin
// settings and appplugins.loadApiFromAPIs is enabled for the request. It
// writes nothing otherwise, or for other plugins, so the legacy handlers after
// it answer.
func (hs *HTTPServer) appSettingsAPIHandler(sub legacyplugins.Subresource) web.Handler {
	if !hs.appSettingsServedByAPI() {
		return func(*contextmodel.ReqContext) {}
	}
	// The API server serves the requests through the router, which serves the
	// settings of every local app plugin.
	h := &legacyplugins.Handler{API: http.HandlerFunc(hs.clientConfigProvider.DirectlyServeHTTP)}
	return func(c *contextmodel.ReqContext) {
		ctx := c.Req.Context()
		if !openfeature.NewDefaultClient().Boolean(ctx, featuremgmt.FlagApppluginsLoadApiFromAPIs, false, openfeature.TransactionContext(ctx)) {
			return
		}
		pluginID := web.Params(c.Req)[":pluginId"]
		p, ok := hs.pluginStore.Plugin(ctx, pluginID)
		if !ok || !p.IsApp() {
			return
		}
		call := legacyplugins.Call{PluginID: pluginID, Subresource: sub}
		if sub == legacyplugins.Resources {
			call.Path = web.Params(c.Req)["*"]
		}
		h.Serve(c.Resp, c.Req, hs.namespacer(c.GetOrgID()), call)
	}
}

// appSettingsServedByAPI reports whether the router serves app plugin settings.
// Like the router, it reads the flag once, at startup.
func (hs *HTTPServer) appSettingsServedByAPI() bool {
	if hs.clientConfigProvider == nil {
		return false
	}
	ctx := context.Background()
	return openfeature.NewDefaultClient().Boolean(ctx, featuremgmt.FlagApppluginsRegisterAPIServer, false, openfeature.TransactionContext(ctx))
}
