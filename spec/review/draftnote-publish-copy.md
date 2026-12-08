# Transfer release review

Writer model confirmed by the user: the application exclusively writes formal document contents. Existing transfer mutex/flock serializes application writes. Do not require coordination with hypothetical external writers.

Independent review found two remaining issues:
1. The frontend discards an operation after an HTTP copy failure with a prepared result, although Git creation may already have reached the remote. Preserve the same operation ID for reconciliation and test the actual response shape.
2. Markdown copies retain source-relative links verbatim, so links resolve under /draftnote/ instead of the original formal document directory. Resolve local links and images while preserving code and external links.

No additional security blocker found within the stated writer model. Full browser regression and final production read-only checks remain release gates.

## Follow-up verification

Both review findings are fixed and independently re-reviewed: APPROVED. The frontend keeps the exact prepared copy operation on unconfirmed HTTP failures; Markdown copying rewrites parsed link destinations without reserializing code or other source text.

Observed final checks: all Go packages pass race tests, vet and build; frontend 29/29 tests and Vite build pass; real Recoll transfer boundary tests pass; isolated authenticated HTTP Git + real Recoll + Chromium copy/edit/publish/overwrite/delete flow passes; four existing workspace browser regressions pass. Canonicalizing wiki module URLs removed duplicate dialog controllers, and removing duplicate path change preparation fixed the blur/confirm race.

Pre-deployment checkpoint: continue. Human dictionary and 1223 document checksums recorded. Production transfer testing is forbidden; verify only read-only rendering and unchanged data after deploying the existing Compose project.

## Deployment result

Existing go-recoll-webui Compose project rebuilt and updated on port 18080. Deployed image: sha256:de3ebfdb0babeacd726a3f9ffb6afeb6a7419a31934e96de7cc3a5acacc91e6e. Previous image retained as go-recoll-webui:before-publish-copy.

Production Chromium read-only check passed: Chinese copy/publish buttons enabled, exactly one dialog controller across formal/Draftnote navigation, formal documents remain read-only, two independent directory sections and sidebar DOM preserved. Browser blocked all /transfer/* requests and performed no transfer actions. Post-check checksum verification passed: human dictionary and 1223 documents unchanged. No commits or code pushes performed.
