package meta

import (
	"fmt"
	"regexp"
	"slices"
)

// X3: a portal page is a list of blocks (列表区块 rendered from a data
// configuration, 组件区块 rendering a registered component). Sizes are the
// presets the layout editor offers; widths count the 12 grid columns of
// sys_portal_layout (6 = half, 12 = full).
var PortalBlockKinds = []string{"list", "component"}
var PortalHeights = []string{"compact", "standard", "tall"}
var PortalWidths = []int{6, 12}

type PortalSizes struct {
	Widths  []int    `json:"widths"`
	Heights []string `json:"heights"`
}

// PortalBlockComponents mirrors the client registry declared by
// portalBlockComponents in web/src/modules/listops/extensions.ts. Publication
// rejects a component block whose key is not listed here, the same way
// UIContracts gates form UI bindings.
var PortalBlockComponents = []string{"inbox", "favorites", "exports"}

var portalBlockKey = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func PortalBlockKeyValid(key string) bool { return portalBlockKey.MatchString(key) }

// ValidatePortalSizes checks the offered and default sizes of a portal block:
// every offered size is a known preset, no preset repeats and each default is
// among the offered ones.
func ValidatePortalSizes(sizes PortalSizes, width int, height string) error {
	if len(sizes.Widths) == 0 || !slices.Contains(sizes.Widths, width) {
		return fmt.Errorf("门户区块可选宽度须包含默认宽度")
	}
	seen := map[int]bool{}
	for _, size := range sizes.Widths {
		if seen[size] || !slices.Contains(PortalWidths, size) {
			return fmt.Errorf("门户区块宽度须为 6 或 12 栏")
		}
		seen[size] = true
	}
	if len(sizes.Heights) == 0 || !slices.Contains(sizes.Heights, height) {
		return fmt.Errorf("门户区块可选高度须包含默认高度")
	}
	heights := map[string]bool{}
	for _, size := range sizes.Heights {
		if heights[size] || !slices.Contains(PortalHeights, size) {
			return fmt.Errorf("门户区块高度须为预设值")
		}
		heights[size] = true
	}
	return nil
}
