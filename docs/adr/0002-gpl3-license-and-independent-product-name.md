# GPL-3.0-or-later License and an Independent Product Name

This repository already has the GPL-3.0 license text, and OpenFOAM is GPL-3.0-or-later. The add-in links only `oblikovati.org/api` (Apache-2.0), and it starts OpenFOAM as a separate program, so the license of OpenFOAM does not force our choice. We select **GPL-3.0-or-later** because dictionary templates and test cases that come from OpenFOAM can then be used with their notices. The trademark is a different subject: the OpenCFD policy does not permit third parties to put the mark in a product name without a written agreement. The product is therefore **Oblikovati Flow** (`com.oblikovati.flow`, module `oblikovati.org/flow`), and its description says that it uses OpenFOAM.

## Considered Options

- **"Oblikovati OpenFOAM" as product name:** Rejected without a written agreement from OpenCFD Limited.
- **Apache-2.0, as OpenVSP and Generative:** Possible for our own code, but then no template or tutorial file from OpenFOAM can be in the repository.
- **GPL-2.0-only, as Elmer and CalculiX:** Rejected. It is not compatible with GPL-3.0 files from OpenFOAM.

## Consequences

- Each Go file has `SPDX-License-Identifier: GPL-3.0-or-later`.
- Code from the Elmer and CalculiX add-ins is GPL-2.0-only. The copyright owner must permit its use here before we copy it. The implementation plan does not depend on such a copy. Generative and OpenVSP code (Apache-2.0) can be used with its notice.
- The About page and the README have the disclaimer that OpenCFD requires: the offering is not approved or endorsed by OpenCFD Limited.
- The repository name contains the mark. Before the repository becomes public, the owner renames it or gets permission. This is a decision for the owner and not legal advice.
- The add-in does not ship OpenFOAM. If a later release does, that release must also obey the source-offer terms of the GPL.
