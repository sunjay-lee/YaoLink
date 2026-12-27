//go:build yaolink_bundle

package manager

import _ "embed"

const Bundled = true

//go:embed assets/YaoLinkService.exe
var serviceImage []byte

//go:embed assets/YaoLinkProvider.dll
var providerImage []byte

//go:embed assets/ProviderSmoke.exe
var smokeImage []byte
