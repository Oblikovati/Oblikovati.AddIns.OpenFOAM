# One Mesh Region for Each CAD Face, with Patch IDs Owned by the Add-In

The value of an integrated CFD tool is that a condition and a result belong to a CAD face. The host gives facets for each face key. The add-in therefore writes **one named surface region for each CAD face** (`F0001`) and for each lid (`L0001`), in metres. `snappyHexMesh` keeps these names as patches. The **Patch Map** in the study connects the ID to the face key. The spike proved this path from named regions to correct patch names and types. Faces are never matched by center or normal, because this fails for equal or moved faces.

## Considered Options

- **Geometric matching, as the Elmer add-in does:** Not necessary here, because the facets already have the face key.
- **Face key as patch name:** Rejected. The key can have characters and a length that a dictionary word does not permit.
- **One region for all walls:** Smaller case, but forces and fields for one face are lost.
- **STEP export and a second CAD kernel in the mesher:** Rejected. It adds a dependency and loses the face keys.

## Consequences

- IDs are given once and are never used again after a deletion. A log from last week still names the correct face.
- Lids are only in the mesh input. They use the boundary points of the face facets, so no new vertices exist on the edge.
- Until host issue #4418 is on the main branch, the add-in calls `face.calculateFacets` for each key and does not use the order of `body.calculateFacets`.
- Parts with many faces make many patches. The plan measures a 1,000-face part. If the cost is high, faces without a condition and without a report request go into one region, and the patch map keeps the list.
