// SPDX-License-Identifier: GPL-3.0-or-later

package panels

// The icons of the tree. They have the layers and the classes of icon.svg, so they are clear on a
// dark and on a light window. The row draws them with 16 pixels, thus each one has only one or two
// shapes in a layer.
var (
	iconFlow = treeIcon("Flow", "A part with the flow through it.",
		`<rect x="2" y="6" width="28" height="20" rx="4"/>`, `<path d="M7 16 H23 M18 11 L23 16 L18 21"/>`)
	iconProgram = treeIcon("OpenFOAM", "The window of a program.",
		`<rect x="3" y="5" width="26" height="22" rx="3"/>`, `<path d="M9 12 L14 16 L9 20 M17 21 H23"/>`)
	iconStudy = treeIcon("Study", "A sheet with text.",
		`<path d="M6 3 H20 L26 9 V29 H6 Z"/>`, `<path d="M11 15 H21 M11 22 H18"/>`)
	iconFluid = treeIcon("Fluid", "A drop with a wave in it.",
		`<path d="M16 2 C23 10 27 15 27 19.5 A11 10.5 0 0 1 5 19.5 C5 15 9 10 16 2 Z"/>`, `<path d="M10 20 Q13 16 16 20 T22 20"/>`)
	iconOpenings = treeIcon("Openings", "The end of a pipe.",
		`<circle cx="16" cy="16" r="13"/>`, `<circle cx="16" cy="16" r="6"/>`)
	iconInlet = treeIcon("Inlet", "An arrow to a wall.",
		`<path d="M22 4 H28 V28 H22 Z"/>`, `<path d="M3 16 H17 M12 10 L18 16 L12 22"/>`)
	iconOutlet = treeIcon("Outlet", "An arrow away from a wall.",
		`<path d="M4 4 H10 V28 H4 Z"/>`, `<path d="M14 16 H28 M23 10 L29 16 L23 22"/>`)
	iconWalls = treeIcon("Walls", "The flow between two walls.",
		`<path d="M3 5 H29 V11 H3 Z M3 21 H29 V27 H3 Z"/>`, `<path d="M6 16 H26"/>`)
	iconMesh = treeIcon("Mesh", "A square of four cells.",
		`<rect x="4" y="4" width="24" height="24"/>`, `<path d="M16 5 V27 M5 16 H27"/>`)
	iconSolve = treeIcon("Solve", "The sign for a start.",
		`<circle cx="16" cy="16" r="13"/>`, `<path d="M13 10 L22 16 L13 22 Z"/>`)
	iconResults = treeIcon("Results", "A curve in a frame.",
		`<rect x="3" y="3" width="26" height="26" rx="2"/>`, `<path d="M8 23 L14 15 L18 19 L24 9"/>`)
	iconSection = treeIcon("Section", "A plane cutting a box.",
		`<rect x="4" y="6" width="24" height="20" rx="2"/>`, `<path d="M16 4 V28"/>`)
	iconStreams = treeIcon("Streamlines", "Curved flow paths.",
		`<rect x="3" y="4" width="26" height="24" rx="3"/>`, `<path d="M7 11 Q16 7 25 11 M7 21 Q16 17 25 21"/>`)
	iconProbe = treeIcon("Probe", "A point on a crosshair.",
		`<circle cx="16" cy="16" r="11"/>`, `<path d="M16 7 V25 M7 16 H25"/>`)
	iconForce = treeIcon("Force", "An arrow pushing a surface.",
		`<path d="M23 5 H28 V27 H23 Z"/>`, `<path d="M5 16 H20 M15 11 L20 16 L15 21"/>`)
)

// treeIcon has the body and the accent in the order of the icon guide of the host. The third layer
// of the guide, the badge, is optional: the row has its own badge.
func treeIcon(title, description, body, accent string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" version="1.1" viewBox="0 0 32 32" width="32" height="32" role="img">` +
		"<title>" + title + "</title><desc>" + description + "</desc>" +
		`<g id="layer-body" class="f-icon-body-top s-icon-body-stroke" fill="#D2D7E2" stroke="#181B22" stroke-width="2">` + body + "</g>" +
		`<g id="layer-accent" class="s-accent-selection-bright" fill="none" stroke="#2DD4BF" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round">` + accent + "</g></svg>"
}
