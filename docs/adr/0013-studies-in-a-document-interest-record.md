# Studies in a Document Interest Record

ADR-0011 puts the **study envelope** in document attributes. We tested this in the live desktop (Rust host, `next/live`, commit 2c4865d44) on 2026-12-25: `attributes.set` accepts the value, but the host does not write it to the `.opd` file. After save, close, and open, the attribute is gone. The user would lose each study without a message. An **interest record** (`documents.addInterest`) kept 5,000 characters in the same test. We therefore store all studies of a document, the **study book**, as JSON text in the `clientData` of one interest record with the client ID `com.oblikovati.flow` and the name `studies`. This ADR replaces only the storage place in ADR-0011. The case store and the owner of a run do not change.

## Considered Options

- **Attributes:** The correct place by the contract, but the data is lost with each save of the present host.
- **Attributes and an interest record together:** Rejected. Two copies can be different, and then a rule must select one.
- **Embedded attachment:** Rejected. The host saves it, but no method reads the bytes back.
- **A file beside the document:** Rejected. A colleague who gets only the `.opd` file has no study, and the host does not tell the path of an open document.

## Consequences

- The contract asks for "extreme economy" in `clientData`. The book has the studies and the reported values, but no log, no mesh, and no field. A usual book has less than 10 kB. The add-in shows a warning above 256 kB.
- The storage is behind one interface (`studybook.Shelf`). When the host saves attributes, a new shelf reads the old record one time and then writes attributes. A live test tells when this is possible.
- The host does not write an empty list of records. The add-in thus writes an empty book and never removes the record.
- A save of the book is an edit of the document: it makes one undo step and sends `model.changed`. The add-in compares geometry fingerprints, so its own save does not make a result stale. An event with a text that the add-in did not write is an undo or a different program, and the text of the document is then the correct one.
- The document has no stable ID on the wire (`id` is a number of the session). A study gets a random ID, and the case folder has only this ID. A copy of a document file has the same study IDs and uses the same case folder. The digest and the fingerprint in the report show if a result belongs to the study.
