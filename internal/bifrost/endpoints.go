// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Bifrost HTTP config-API endpoint paths, centralized so the (verification-owed)
// exact routes live in one place. The ansible integration confirms the providers
// collection and the per-provider keys sub-resource
// (`POST /api/providers/<name>/keys`); the config, routes, and virtual-key paths
// are modeled from the same /api convention and are flagged in DESIGN.md as
// pending confirmation against a live bifrost-http build. Keeping them here makes
// a future correction a one-line change per path rather than a scatter across
// resources.
package bifrost

import "strings"

const (
	// configPath is the gateway-wide settings document (GET/PUT).
	configPath = "/config"
	// providersPath is the backend-provider collection.
	providersPath = "/providers"
	// routesPath is the model-routing collection (public model name → target).
	routesPath = "/routes"
	// virtualKeysPath is the governance virtual-key collection.
	virtualKeysPath = "/governance/virtual-keys"
)

// Exported endpoint helpers for the provider layer (internal/provider), which
// builds the same /api paths but cannot see the unexported constants. Kept as
// thin wrappers so the routes stay defined in exactly one place.
func ConfigPath() string                  { return configPath }
func ProvidersPath() string               { return providersPath }
func ProviderPath(name string) string     { return providerPath(name) }
func ProviderKeysPath(name string) string { return providerKeysPath(name) }
func RoutesPath() string                  { return routesPath }
func RoutePath(publicName string) string  { return routePath(publicName) }
func VirtualKeysPath() string             { return virtualKeysPath }
func VirtualKeyPath(name string) string   { return virtualKeyPath(name) }

// providerPath is the path for a single backend provider by name.
func providerPath(name string) string {
	return providersPath + "/" + pathEscapeSegment(name)
}

// providerKeysPath is the per-provider API-key sub-resource (confirmed by the
// ansible bifrost integration: `POST /api/providers/<name>/keys`).
func providerKeysPath(name string) string {
	return providerPath(name) + "/keys"
}

// routePath is the path for a single model route by its public model name.
func routePath(publicName string) string {
	return routesPath + "/" + pathEscapeSegment(publicName)
}

// virtualKeyPath is the path for a single virtual key by name.
func virtualKeyPath(name string) string {
	return virtualKeysPath + "/" + pathEscapeSegment(name)
}

// pathEscapeSegment makes a name safe as a single URL path segment. Bifrost
// provider/route/key names are slugs (letters, digits, dash, underscore, dot);
// a slash would otherwise split the path, so it is the one character we replace.
// Pure — unit-tested.
func pathEscapeSegment(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "/", "%2F")
}
