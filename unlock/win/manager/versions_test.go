package manager

import (
	"encoding/hex"
	"io/fs"
	"maps"
	"testing"
)

func TestImageSet(t *testing.T) {
	current := map[string][32]byte{"service": {1}, "provider": {2}, "smoke": {3}}
	var old, second [32]byte
	if n, err := hex.Decode(old[:], []byte(previewOneSHA)); err != nil || n != len(old) {
		t.Fatal("invalid preview-1 service digest")
	}
	if n, err := hex.Decode(second[:], []byte(previewTwoSHA)); err != nil || n != len(second) || old == second {
		t.Fatal("invalid preview-2 service digest")
	}
	cases := []struct {
		name    string
		service [32]byte
		alter   string
		want    imageSet
	}{
		{"current", current["service"], "", currentSet},
		{"preview 1", old, "", previewOne},
		{"preview 2", second, "", previewTwo},
		{"preview 2 tampered DLL", second, "provider", unrecognized},
		{"preview 2 missing DLL", second, "missing", unrecognized},
		{"preview 2 tampered smoke", second, "smoke", unrecognized},
		{"foreign", [32]byte{9}, "", unrecognized},
		{"tampered provider", old, "provider", unrecognized},
		{"tampered smoke", old, "smoke", unrecognized},
		{"missing file", old, "missing", unrecognized},
		{"new mixed set", current["service"], "provider", unrecognized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := maps.Clone(current)
			installed["service"] = tc.service
			if tc.alter == "missing" {
				delete(installed, "provider")
			} else if tc.alter != "" {
				installed[tc.alter] = [32]byte{9}
			}
			got := identifyImages(current, "service", func(name string) ([32]byte, error) {
				sum, ok := installed[name]
				if !ok {
					return sum, fs.ErrNotExist
				}
				return sum, nil
			})
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUpgradeMatrix(t *testing.T) {
	for _, images := range []imageSet{unrecognized, previewOne, previewTwo, currentSet} {
		for _, version := range []int{-1, 0, 1, 2, 3, 4} {
			upgrade := images == previewOne && version == 0 || images == previewTwo && version == 2
			valid := upgrade || images == currentSet && version == 3
			if images.canUpgrade(version) != upgrade || images.matchesConfig(version) != valid {
				t.Fatalf("component/config mismatch for set %d, version %d", images, version)
			}
		}
	}
}

func TestCompatibleServiceUpdate(t *testing.T) {
	var prev [32]byte
	if n, e := hex.Decode(prev[:], []byte(stableV3SHA)); e != nil || n != 32 {
		t.Fatal("pinned release hash")
	}
	expected := map[string][32]byte{"service": {11}, "provider": {12}, "smoke": {13}}
	for _, damage := range []string{"", "provider", "smoke", "service"} {
		actual := maps.Clone(expected)
		actual["service"] = prev
		if damage != "" {
			actual[damage] = [32]byte{3}
		}
		found := identifyImages(expected, "service", func(key string) ([32]byte, error) { return actual[key], nil })
		if damage != "" && found != unrecognized {
			t.Fatal("damaged set accepted", damage)
		}
		if damage == "" && (found != previousV3 || !found.matchesConfig(3) || found.canUpgrade(3) || found.matchesConfig(2)) {
			t.Fatal("wrong update class")
		}
	}
}
