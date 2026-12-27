package manager

import "encoding/hex"

const (
	previewOneSHA = "bb75dd8bd189c443284239fdd4075eea248ed441ad8f55fcfd00ccf32dad3d0b"
	previewTwoSHA = "d3c83760f5c9ee4b5207a83ced0fe9be80399298ed7eed9c9fdd735272240813"
	stableV3SHA   = "d9177c66289ec56bc1a1bb357ae2ec6f2a27c1cfc12e8d351625a6c0539c7d45"
	configVersion = 3
)

type imageSet uint8

const (
	unrecognized imageSet = iota
	currentSet
	previewOne
	previewTwo
	previousV3
)

func (s imageSet) matchesConfig(version int) bool {
	return (s == currentSet || s == previousV3) && version == configVersion ||
		s == previewOne && version == 0 ||
		s == previewTwo && version == 2
}

func (s imageSet) canUpgrade(version int) bool {
	return (s == previewOne || s == previewTwo) && s.matchesConfig(version)
}

// A matching service alone never qualifies. Only the service may differ
// from this release, and only by a pinned digest of a known previous service.
func identifyImages(expectedImages map[string][32]byte, service string, read func(string) ([32]byte, error)) imageSet {
	if _, ok := expectedImages[service]; !ok || len(expectedImages) != 3 {
		return unrecognized
	}
	set := currentSet
	for name, expected := range expectedImages {
		actual, err := read(name)
		if err != nil {
			return unrecognized
		}
		if expected == actual {
			continue
		}
		if name != service {
			return unrecognized
		}
		switch hex.EncodeToString(actual[:]) {
		case previewOneSHA:
			set = previewOne
		case stableV3SHA:
			set = previousV3
		case previewTwoSHA:
			set = previewTwo
		default:
			return unrecognized
		}
	}
	return set
}
