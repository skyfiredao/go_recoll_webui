# Design

Two explicit actions connect the independent file library and Draftnote Git. Copy retains the formal original, converts HTML into Markdown locally, creates a new note and confirms a normal Git push before opening the editor. Publish confirms a relative destination and optional overwrite/removal, then writes the correct format, refreshes the catalog/index and only then considers removing the exact confirmed Draftnote version.

No distributed transaction is promised between disk, SQLite, Recoll and Git. A metadata-only journal identifies completed stages and exposes partial results. A failed index means the written file may exist but source cleanup has not run. Failed or ambiguous Git cleanup is reported as pending, not falsely reported as untouched or fully successful. Retrying an operation verifies the already-written hash and never overwrites newer contents.

Paths are confined to DocumentsDir with rooted operations and parent/symlink validation, including nonexistent destinations. Overwrite requires explicit consent and a matching preview destination hash. Draftnote versions bind repository/branch and note blob. Temporary output is atomic and never indexed as a document. No broad file deletion, force push, or default-overwrite behavior.

Copy and publish preserve App wire compatibility and encryption. Only transfer metadata is durable in transfers.db, not plaintext note buffers or secrets. Standalone file reading/rendering remains independent of the configured Draftnote connection. Only the explicit Publish action can mutate formal document contents; no formal editor is introduced.

Tests use temporary documents, an authenticated HTTP Git fixture, real isolated Recoll and Chromium dialogs; failure tests include stale sources/targets, network rejection, index failure, duplicate submissions, path traversal/symlinks and restart/retry stages.
