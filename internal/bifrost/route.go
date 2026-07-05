// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Model-route request-body builders + id parsing for bifrost_model_route. This is
// where netbox-ai's gateway routing maps: a GatewayRoute's public_name and its
// ordered GatewayRouteTargets (each a deployment's served_model_name on a
// provider) become a Bifrost route from a public model alias to a target
// provider/model with routing params. Pure — unit-tested.
package bifrost

import (
	"fmt"
	"strings"
)

// RouteSpec is the declared shape of a model route: the public alias clients call
// and the concrete target it resolves to, plus optional routing params.
type RouteSpec struct {
	ModelAlias     string         // public model name clients request
	TargetProvider string         // backend provider name (see ProviderSpec.Name)
	TargetModel    string         // model name the provider serves
	Weight         int            // relative weight among equal-order targets (0 → omitted)
	Order          int            // selection order; lower is preferred (0 → omitted)
	Params         map[string]any // extra routing params (context, parallelism, …)
}

// RouteBodyKeys are the top-level keys bifrost_model_route manages on the route
// object.
var RouteBodyKeys = []string{"model", "provider", "target_model", "weight", "order", "params"}

// BuildRouteBody renders the JSON create/update body for a model route.
func BuildRouteBody(s RouteSpec) ([]byte, error) {
	fields := map[string]any{
		"model":        s.ModelAlias,
		"provider":     s.TargetProvider,
		"target_model": s.TargetModel,
	}
	if s.Weight > 0 {
		fields["weight"] = s.Weight
	}
	if s.Order > 0 {
		fields["order"] = s.Order
	}
	if len(s.Params) > 0 {
		fields["params"] = s.Params
	}
	return marshalObject(fields)
}

// RouteID composes the resource id for a route: "<provider>/<model_alias>". A
// route is identified by the alias it publishes and the provider it targets, so
// the same alias can fan out to multiple providers as distinct resources.
func RouteID(targetProvider, modelAlias string) string {
	return targetProvider + "/" + modelAlias
}

// ParseRouteID splits a "<provider>/<model_alias>" id back into its parts. The
// alias may itself contain slashes (e.g. a namespaced model name), so only the
// first segment is the provider. An id without a slash is an error.
func ParseRouteID(id string) (targetProvider, modelAlias string, err error) {
	id = strings.TrimSpace(id)
	i := strings.Index(id, "/")
	if i <= 0 || i == len(id)-1 {
		return "", "", fmt.Errorf("invalid route id %q: expected <provider>/<model_alias>", id)
	}
	return id[:i], id[i+1:], nil
}
