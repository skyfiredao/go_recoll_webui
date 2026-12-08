# Dependency migration follow-up

Approved scope: migrate Android networking, migrate random-number/AEAD APIs while retaining data compatibility, fix the four browser regressions, and classify/update applicable Wiki runtime dependencies. Unused Linux desktop and RPM functionality is not an update requirement.

This follow-up supersedes the retained Reqwest/Rand/AES and failing-browser status in the initial `2d888a3.md` review.

## Native changes

- Reqwest 0.13.5; Android rustls-platform-verifier 0.7.1, JNI 0.22.4 and Android Kotlin component 0.2.0.
- The storage plugin constructor initializes system certificate verification using the application context before Tauri plugin registration returns and before a synchronization client is created.
- The Android generator derives the Kotlin component version from Cargo.lock and installs the upstream keep rule. Storage access and existing debug signing configuration remain.
- Rand 0.10.3, AES-GCM 0.11.1 and AES-GCM-SIV 0.12.1. Version bytes, nonce/key/tag sizes, deterministic note-segment nonce derivation, AAD and serialized ciphertext layout remain unchanged. Encryption obtains fallible system randomness and reports failure instead of encrypting without a nonce.
- Independent security/correctness review approved initialization ordering, JNI global-reference ownership/error propagation, certificate and hostname verification, feature selection and ciphertext compatibility.

Observed native verification: 137 core tests and 151 desktop tests pass; core/desktop check, build and clippy complete. Three fixed legacy/NIST interoperability regressions pass, as do Go/Rust encoding and decoding fixtures. Three Android generator tests pass. JNI tests cover invalid context, initialization and repeated initialization; TLS tests reject an untrusted issuer and wrong hostname while accepting the synthetic trusted issuer. HTTP origin, credentials, query and gzip checks pass.

Android ARM64 check and shared-library build both passed with `--locked`, using official Google NDK r27c (27.2.12479018), Clang 18.0.3 and Android API 24. Google's published archive size and checksum were verified. Native ARM64 Rust compiled the project; an isolated amd64 container ran the NDK compiler/linker. ELF inspection confirmed a 64-bit AArch64 shared library exporting `Java_com_draftnote_desktop_StoragePlugin_initializeTls`. The owned compiler container was stopped. This verification required no further repository source changes.

## Browser corrections

1. Replaced obsolete Draftnote anchor/history selectors with current sidebar tag and revision controls, preserving all behavior checks.
2. Used fractional DOM rectangles consistently instead of ChromeDriver's rounded dimensions. The 0.1-pixel tolerance is unchanged.
3. Compared transfer-button colors in the same settled, non-hover interaction state. Exact color equality remains.
4. Replaced queries against departed form nodes with checks of a new, fully loaded document and expected route/form values. Applied the same correction to import and configuration navigation waits found by the twin search.

No production CSS/JS change, sleeps or assertion weakening was introduced for these failures. The two original browser-environment runs and two final Python 3.15 runtime runs all pass the full Go race suite and eight enabled browser suites. Each log has 182 line-anchored PASS results, no failures and no skips. Independent Standards/Spec review approved the changes.

## Wiki runtime

Python is now 3.15.2 and Recoll is 1.43.16 from official trixie-backports. Stable-security libcurl is intentionally retained rather than replaced by the backport lacking its recent HTTP/2 fix. The image's actual entrypoint, HTTP Markdown/assets, indexing, search, erasure, retries, Chinese paths, and BZIP2/LZMA/Zstandard ZIP members pass isolated checks.

The [runtime dependency decisions](../security/runtime-dependencies.md) identify necessary components, unused vulnerability conditions and remaining XML/XSLT/Expat announcements with their retention reasons.
