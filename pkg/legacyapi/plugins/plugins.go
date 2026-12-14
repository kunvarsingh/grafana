// Package plugins serves the legacy app plugin endpoints
// /api/plugins/:pluginId/health and /api/plugins/:pluginId/resources/* from the
// app settings API, which serves each app plugin's settings as
// /apis/<pluginId>/v0alpha1/namespaces/<namespace>/app/instance.
//
// It depends only on net/http, so any host can mount it with its own API
// upstream: single-tenant Grafana passes its in-process API server, and a
// gateway can pass a proxy to the grafana-router.
package plugins

import (
	"errors"
	"strings"
)

// SettingsVersion is the app settings API version the legacy endpoints call.
const SettingsVersion = "v0alpha1"

const (
	settingsResource = "app"
	settingsName     = "instance"
	legacyPrefix     = "/api/plugins/"
)

// Subresource is the settings subresource a legacy endpoint is served by.
type Subresource string

const (
	Health    Subresource = "health"
	Resources Subresource = "resources"
)

// Call is a call to a legacy app plugin endpoint.
type Call struct {
	PluginID    string
	Subresource Subresource
	// Path is the plugin resource path, the part after resources/, for Resources.
	Path string
}

var errInvalidCall = errors.New("invalid plugin call")

// ParsePath parses the path of a legacy endpoint, such as
// /api/plugins/my-app/resources/items. It reports false for any other path.
func ParsePath(p string) (Call, bool) {
	rest, ok := strings.CutPrefix(p, legacyPrefix)
	if !ok {
		return Call{}, false
	}
	pluginID, rest, _ := strings.Cut(rest, "/")
	sub, path, hasPath := strings.Cut(rest, "/")
	var call Call
	switch Subresource(sub) {
	case Health:
		if hasPath {
			return Call{}, false
		}
		call = Call{PluginID: pluginID, Subresource: Health}
	case Resources:
		call = Call{PluginID: pluginID, Subresource: Resources, Path: path}
	default:
		return Call{}, false
	}
	if call.validate() != nil {
		return Call{}, false
	}
	return call, true
}

// SettingsPath is the path of an app plugin's settings in the app settings API.
func SettingsPath(namespace, pluginID string) string {
	return "/apis/" + pluginID + "/" + SettingsVersion + "/namespaces/" + namespace + "/" + settingsResource + "/" + settingsName
}

// APIPath is the path the app settings API serves the call at.
func (c Call) APIPath(namespace string) string {
	p := SettingsPath(namespace, c.PluginID) + "/" + string(c.Subresource)
	if c.Path != "" {
		p += "/" + c.Path
	}
	return p
}

// validate refuses plugin IDs and resource paths that could address a
// different API path once they are joined into one: path separators in the
// plugin ID, and dot segments anywhere, which a proxy may resolve.
func (c Call) validate() error {
	if c.PluginID == "" || strings.Contains(c.PluginID, "/") || isDotSegment(c.PluginID) {
		return errInvalidCall
	}
	switch c.Subresource {
	case Health:
		if c.Path != "" {
			return errInvalidCall
		}
	case Resources:
		for segment := range strings.SplitSeq(c.Path, "/") {
			if isDotSegment(segment) {
				return errInvalidCall
			}
		}
	default:
		return errInvalidCall
	}
	return nil
}

func isDotSegment(s string) bool {
	return s == "." || s == ".."
}
