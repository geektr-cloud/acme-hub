package acmehub_test

import (
	"fmt"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func ExampleParseEndpoint() {
	endpoint, err := acmehub.ParseEndpoint("https://acme.example.com/base/", false)
	fmt.Println(endpoint, err)

	_, err = acmehub.ParseEndpoint("http://acme.example.com", false)
	fmt.Println(err)

	// Output:
	// https://acme.example.com/base <nil>
	// acmehub: insecure endpoint: endpoint must use https: http://acme.example.com
}
