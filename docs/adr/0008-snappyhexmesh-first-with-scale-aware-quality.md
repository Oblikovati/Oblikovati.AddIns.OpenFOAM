# `snappyHexMesh` First, with Limits from the Local Cell Size

The mesher must keep patch names, make wall layers, run in parallel, and exist in each installation. `snappyHexMesh` does all of this and starts from facets, which the host has. We use it as the first and only mesher until M5, with a generated `blockMesh` background. Its shipped defaults have absolute limits such as `minVol 1e-13`, which are wrong for small CAD parts. The generator therefore calculates **all quality limits from the local cell size** and writes the complete quality dictionary.

## Considered Options

- **Gmsh, as Elmer and CalculiX use:** Good tetrahedra, but wall layers on general CAD facets are weak, and it adds a dependency. It returns in M5 as an import format.
- **cfMesh:** Good layers, but it is a separate plugin and is not in all packages.
- **Own mesher in Go:** Rejected. This is a product of its own.

## Consequences

- Leak detection is part of the mesher: the case gives one point inside and one outside, and the mesher writes the leak path. We show this path and make no second algorithm.
- Layers can be partial. The add-in reads the layer table and reports the coverage for each patch. The spike got 3 of 3 layers on 100 % of the thickness for a pipe, which is an easy shape.
- Feature edges come from host edges and not from an angle search, so designed edges stay sharp.
- Thin gaps need many cells. The estimate shows this before the run.
