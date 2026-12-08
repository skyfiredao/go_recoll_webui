# Publish UI corrections

Approved in chat: debounce path preview and stabilize dialog height; create nested publish directories only after confirmation; add independent version-bound Git deletion with confirmation; give Publish and Copy identical blue action styling. These supersede the earlier existing-directory-only restriction. Formal document contents are written exclusively by this application.

Independent review found one follow-up: when navigating away during deletion, the replacement note's delete button stayed disabled after the pending request completed. A regression now mounts the replacement article and checks that completion restores its control without navigating away or enabling deletion of an already-deleted original.

Observed checks so far: frontend 33 tests passed; all Go packages passed race tests; real Recoll transfer tests passed; actual isolated HTTP Git + Recoll + Chromium flow passed all four requested corrections, cancellation/non-mutation, nested directory publication, independent deletion confirmation and push, mobile layout and stable sidebar. Final follow-up review, final build/regression and deployment checks pending.

## Release gate

Follow-up independently approved after the replacement-button regression passed. Final frontend build and 33 tests pass; Go vet/build pass; Go server suite passes three consecutive runs in the standard build container; old four workspace browser regressions and full new transfer browser flow pass after the final build. Reviewer's host-only settings form test failure was not reproduced in the supported container commands; no unrelated settings change made.

Pre-deployment checkpoint: continue. Current human dictionary and 1224 document hashes recorded. Production tests must block all transfer and note-delete requests.

## Deployed

Updated the existing Compose service on port 18080 to image sha256:eb0e3a00c93ce85777765432cc1205216823ac2ea8dc296d65b4b032ff6fe7cf. Production Chromium check passed with all transfer/delete requests blocked: matching blue copy/publish buttons, independent delete button enabled, one dialog controller, read-only rendering and stable sidebar. Post-deployment human dictionary and all 1224 document hashes match the baseline. No real-data transfer/delete test or code commit/push performed.
