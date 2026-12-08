# Publish and edit copies

On a formal file document, choose the top-right Copy to Draftnote Edit action and confirm. HTML is converted to Markdown and copied into a new Git note; the formal original is retained. The successful push opens the new note editor. Conversion warnings identify unsupported complex formatting.

On a current editable Draftnote note, choose Publish. Confirm a path under the formal library. Overwrite-existing and delete-Draftnote-original are both off initially. Cancel before confirmation does not write documents or push Git. Publishing emits Markdown or HTML according to the selected suffix; the file and search index are verified before optional source deletion.

Partial failures show their actual stage. Retry the same operation to finish pending indexing/cleanup; do not assume a timed-out request had no effect. If the note or published destination changes, resolve the conflict instead of forcing an overwrite or deletion. Formal documents remain read-only except for this confirmed publishing operation.
