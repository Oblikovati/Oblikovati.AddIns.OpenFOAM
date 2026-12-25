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
- A save of the book is an edit of the document: it makes one undo step and sends `model.changed`. The host can send one event for two changes, so the add-in does not look for the event of its own save. After each event it compares the text of the book, and 500 ms after the last event it reads the part and compares geometry fingerprints. Its own save thus does not make a result stale. An event with a text that the add-in did not write is an undo or a different program, and the text of the document is then the correct one.
- The document has no stable ID on the wire (`id` is a number of the session). A study gets a random ID, and the case folder has only this ID. A copy of a document file has the same study IDs and uses the same case folder. A run in one copy thus replaces the fields of the other, and **the delete of a study in one copy removes the fields of the other**. The reported values stay in each document. This is a known limit, because Flow cannot see that two documents share a study. The digest and the fingerprint in the report show if a result belongs to the study. The digest does not include the name of the study, because a name does not change the flow.
- A value goes into the document 400 ms after the last key. The host writes a file before the add-in gets the event of its command, so a save in this time does not have the value. The document then counts as changed, and the next save has it. When the user saves and closes the document in this time, the host accepts the close without a question, because it does not know the value yet. **The last value is then lost without a message.** We measured this with `documents.save` and with Ctrl+S. A close directly after a key, without a save, has the same gap; we did not measure it. Only an event of the host before a save or a close can remove this gap.
