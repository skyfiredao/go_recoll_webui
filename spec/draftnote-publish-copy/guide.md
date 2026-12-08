# Deployment and recovery

Build the existing multi-stage image after frontend tests/build and Go race/vet. Verify dialogs and both directions with isolated documents/Git/Recoll, never by publishing or deleting real notes. Record human dictionary and document hashes before deploying the existing Compose project with the same ~/workspace/data mount and port 18080.

The periodic indexer and publisher must use the same webui-index.lock in the Recoll configuration directory. Missing/failed indexing is an explicit incomplete publish stage, never permission to delete the source note. Fix the external cause and retry the same operation while its source/target versions still match.

Copy/publish may have reached disk or remote Git when a response is lost. Consult the operation result and reconcile immutable IDs/checksums before retrying. Do not create a replacement note or repeat overwrite merely because an HTTP request timed out.

Before image rollback, stop new transfer work and allow active work to finish or remain recorded for explicit retry. Keep the data root, including transfers.db. Do not rewind Git history, reset note caches, restore a broad old backup over current files or undo user modifications automatically. Older images ignore the new transfer journal; wiki.db schema is unchanged.
