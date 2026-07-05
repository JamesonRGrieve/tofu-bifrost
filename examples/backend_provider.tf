# SPDX-License-Identifier: AGPL-3.0-or-later
#
# A backend upstream — realizes a netbox-ai InferenceDeployment's backing
# ServiceInstance (a vLLM/SGLang/Ollama endpoint) as a Bifrost provider. The
# upstream api_key is WRITE-ONLY (injected from OpenBao, never stored in state);
# a no-auth backend (vLLM/Ollama/local) simply omits it.

variable "openai_api_key" {
  type      = string
  sensitive = true
  default   = ""
}

# A local vLLM endpoint — no upstream auth.
resource "bifrost_provider" "vllm_coder" {
  name     = "vllm-coder"
  type     = "vllm"
  base_url = "http://10.0.0.5:8000/v1"
  weight   = 2
}

# An OpenAI-compatible upstream — key injected at apply.
resource "bifrost_provider" "openai" {
  name     = "openai"
  type     = "openai"
  base_url = "https://api.openai.com/v1"
  api_key  = var.openai_api_key
}
