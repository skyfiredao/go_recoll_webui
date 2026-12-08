# Mermaid 12 and ELK review

Approved scope: Draftnote App and Wiki pin Mermaid 12.2.0, use explicit ELK layout and classic appearance, retain themes and security behavior. User also approved supported high-version Node builds and exposing the two ignored Wiki dependency manifests.

Independent review passed implementation and found one documentation error: Mermaid's Node 22.12 minimum is not the full development/test dependency requirement. Locked jsdom requires ^22.22.2, ^24.15.0 or >=26.0.0. Both READMEs now consistently specify the tested Node 26 LTS environment, matching all four App frontend jobs and Wiki's Docker frontend stage.

Observed checks: App 11 tests and Wiki 43 tests pass on Node 26.13.0; both Vite builds pass. Actual built App preview/history/zoom/theme and Wiki/Draftnote web entries match explicit ELK, differ from Dagre, and have orthogonal routing points with bends. Custom styles, Chinese labels and existing sanitization checks pass. Wiki Go race and existing browser transfer/editor regressions pass. Native Tauri packages and remote CI were not built or triggered.
