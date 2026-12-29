package ui

import "github.com/egoist/mygo/ui"

// ApplyShadowSpec attaches the shared L1/L2 elevation to an element: a 0.5 pt
// ring shadow plus the diffuse drop shadow, matching --l1-shadow/--l2-shadow.
func ApplyShadowSpec(el ui.Element, spec ShadowSpec) ui.Element {
	el = el.Shadow(0, 0, 0, spec.StrokeWidth, spec.StrokeColor)
	return el.Shadow(0, spec.OffsetY, spec.Blur, spec.Spread, spec.Color)
}
