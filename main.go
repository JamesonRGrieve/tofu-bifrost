// SPDX-License-Identifier: AGPL-3.0-or-later

// Command tofu-bifrost is the OpenTofu/Terraform provider plugin entrypoint for
// managing the Bifrost LLM gateway: install/version + service (over SSH), and
// gateway configuration — backend providers, model routes, and virtual keys
// (over Bifrost's HTTP config API). It is the consumer-side realizer of the
// netbox-ai model catalog + gateway routing (netbox-ai is the source of truth;
// a tofu/ consumer module maps its objects onto these resources).
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JamesonRGrieve/tofu-bifrost/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

// version is overridden at build time via -ldflags.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/jamesonrgrieve/bifrost",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
