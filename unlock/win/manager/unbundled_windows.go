//go:build !yaolink_bundle

package manager

// A development build supports normal desktop use without any login payload.
const Bundled = false

var serviceImage, providerImage, smokeImage []byte
