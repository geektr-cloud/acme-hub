package certkit

import acmehub "github.com/geektr-cloud/acme-hub/integrations/acmehub-sdk"

// Cert is the certificate material returned by the acme-hub issue endpoint.
// It is the SDK's Certificate: the CLI no longer owns response decoding or
// material validation.
type Cert = acmehub.Certificate
