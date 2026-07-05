# SPDX-License-Identifier: AGPL-3.0-or-later
#
# A model route — realizes a netbox-ai GatewayRoute + GatewayRouteTarget: a
# public alias clients request, resolved to a target backend provider/model with
# routing params. The same alias can fan out to several providers as distinct
# resources (its id is `<target_provider>/<model_alias>`), ordered by `order`.

resource "bifrost_model_route" "coder_primary" {
  model_alias     = "coder"
  target_provider = bifrost_provider.vllm_coder.name
  target_model    = "qwen3-coder-30b"
  order           = 1
  weight          = 2

  params = {
    max_model_len = "32768"
  }
}

# Fallback for the same public alias on a second provider (lower preference).
resource "bifrost_model_route" "coder_fallback" {
  model_alias     = "coder"
  target_provider = bifrost_provider.openai.name
  target_model    = "gpt-4o-mini"
  order           = 2
}
