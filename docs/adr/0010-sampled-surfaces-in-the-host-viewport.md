# Sampled Surfaces in the Host Viewport, Complete Fields on Disk

A volume result can have gigabytes, and the host accepts client graphics as JSON arrays. We never load the volume field into the host. The solver or `postProcess` writes **sampled surfaces and lines** as VTP. A small Go reader turns them into client graphics with the host colormaps and legend. ParaView stays the tool for deep analysis and opens the same case.

## Considered Options

- **Embed VTK or ParaView:** Rejected. It adds a large C++ dependency and a window that does not follow the Design System.
- **Read the native fields and cut in Go:** Possible, but it makes a second interpolation that can differ from OpenFOAM. The reader must also follow decomposed cases.
- **Glyphs and volumes from the full field:** Not in the first scope.

## Consequences

- A new plane costs one `postProcess` run. The spike measured 1.2 s for a small case. Larger cases need more time, and the old plane stays until the new one is ready.
- `streamLine` needs `-fields` in `postProcess` and an `axis` entry in the seed set. Without them there are no lines. The generator always writes them, and the evidence rule checks for lines.
- A triangle budget limits the view. All numbers come from the complete data on disk.
- If the M1 measurement shows that JSON is the limit, we ask for binary buffers in `Oblikovati.API` first (contract first) and do not make a private channel.
