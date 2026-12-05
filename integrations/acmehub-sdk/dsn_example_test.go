package acmehub_test

import (
	"fmt"
	"os"

	acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"
)

func ExampleParseDSN() {
	_ = os.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	defer func() { _ = os.Unsetenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN") }()

	config, err := acmehub.ParseDSN("acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud")
	if err != nil {
		fmt.Println("parse error:", err)
		return
	}
	fmt.Println(config.ConsumerID)
	fmt.Println(config.Endpoint)
	fmt.Println(config)
	fmt.Printf("%#v\n", config)

	// Output:
	// 0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192
	// https://acme.geektr.cloud
	// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
	// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
}

func ExampleMustParseDSN() {
	_ = os.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	defer func() { _ = os.Unsetenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN") }()

	config := acmehub.MustParseDSN("acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud")
	fmt.Println(config.String())

	// Output:
	// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
}

func ExampleEncodeDSN() {
	_ = os.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	defer func() { _ = os.Unsetenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN") }()

	encoded, err := acmehub.EncodeDSN(acmehub.DSNConfig{
		ConsumerID: "0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192",
		Token:      "s3cr3t",
		Endpoint:   "https://acme.geektr.cloud",
	})
	if err != nil {
		fmt.Println("encode error:", err)
		return
	}
	// Treat encoded as secret. Parse it again rather than logging it.
	config, err := acmehub.ParseDSN(encoded)
	if err != nil {
		fmt.Println("round-trip error:", err)
		return
	}
	fmt.Println(config.Endpoint)
	fmt.Println(config.String())

	// Output:
	// https://acme.geektr.cloud
	// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
}

func ExampleDSNFromEnv() {
	_ = os.Setenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN", "")
	defer func() { _ = os.Unsetenv("ACMEHUB_DEBUG_INSECURE_HTTP_DSN") }()
	_ = os.Setenv("ACMEHUB_DSN", "acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:s3cr3t@acme.geektr.cloud")
	defer func() { _ = os.Unsetenv("ACMEHUB_DSN") }()

	config, err := acmehub.DSNFromEnv()
	if err != nil {
		fmt.Println("environment error:", err)
		return
	}
	fmt.Println(config.Endpoint)
	fmt.Println(config.String())

	// Output:
	// https://acme.geektr.cloud
	// acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:xxxxx@acme.geektr.cloud
}
