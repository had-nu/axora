# Axora terminal presentation

This presentation layer adapts the design principles from Wardex's terminal UI while retaining Axora's evidence assessment semantics. It introduces no new assessment criteria or compliance claims.

- Header: product, operation and assessment engine version.
- Session: organisation, profile, declared scope and source run identity.
- Summary: explicit denominators, statuses and confidence, never a manufactured overall compliance percentage.
- Results: aligned responsive tables followed by detailed findings or treatment records.
- Traceability: full hashes and evidence references, wrapped rather than truncated.

The UI package handles TTY capabilities, ANSI palette, safe display strings and width. Report adapters supply typed results; they do not reinterpret findings. Risk and evidence projections remain independent from control implementation.

| Destination | Automatic format |
|---|---|
| Interactive | Terminal text (cards, tables) |
| Files, pipes and CI | Markdown; JSON for validation/history |
| Explicit JSON/CSV/Markdown | Original structured serializer, no UI decoration |
| Explicit text redirected | Plain text, no ANSI |
| NO_COLOR | Interactive layout, no colour |
| TERM=dumb / non-UTF-8 locale | ASCII fallback |

Colour is redundant with textual status labels. Terminal-only sanitisation strips ANSI control strings and handles invalid UTF-8/format controls; common credential-bearing URL components are masked. Structured output formats retain original field values as before (CSV retains its pre-existing spreadsheet safety handling). Do not use the renderer as a general secret detection system.

The implementation uses the same standard terminal mechanism as Wardex, via a pinned Go x/term dependency and its indirect x/sys dependency. The assessment engine is unchanged.

## Verification

Run the deterministic ASCII golden test and profile matrix with go test ./internal/ui. Existing report serializer tests and the end-to-end synthetic case remain covered by go test ./... . The terminal presentation is also exercised through an actual PTY at 100+ and 38 columns, with ANSI truecolour, NO_COLOR and TERM=dumb, and through redirected JSON/Markdown/text.
