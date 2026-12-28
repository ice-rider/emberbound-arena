# #76 · first playable screen validation

Run on the actual compiled frontend and Go battle HTTP handler, not a local simulator or mocked response. All evidence files are browser screenshots compressed to WebP; they are documentation, not bundled assets.

| First visit (390×844) | New deployment | Battle | Result |
|:-:|:-:|:-:|:-:|
| [![Start](after-root-390x844.webp)](after-root-390x844.webp) | [![Formation](after-formation-390x844.webp)](after-formation-390x844.webp) | [![Battle](after-battle-390x844.webp)](after-battle-390x844.webp) | [![Outcome](after-result-390x844.webp)](after-result-390x844.webp) |

Before: [initial route](before-root-390x844.webp) · [formation editor](before-formation-390x844.webp).

| CSS viewport | New first visit, no hash | Formation |
|---|---|---|
| 320×568 | [scene](after-root-320x568.webp) | [formation](after-formation-320x568.webp) |
| 360×740 | [scene](after-root-360x740.webp) | [formation](after-formation-360x740.webp) |
| 360×800 | [scene](after-root-360x800.webp) | [formation](after-formation-360x800.webp) |
| 390×844 | [scene](after-root-390x844.webp) | [formation](after-formation-390x844.webp) |
| 1366×768 | [scene](after-root-1366x768.webp) | [formation](after-formation-1366x768.webp) |

**Actual run:** fresh root → one tap → HTTP 200 on `/api/v1/battles/simulate`; 10 fighters, 1,129 recorded events, 955 × 50 milliseconds, attacker victory. The result is displayed over the paused field. Advancing to the next catalog encounter showed «Перевал бумажных змеев», retaining Ивен, Орра, Вей, Саэли, Кирса. Below 760px the fight action does not require scrolling: its bottom edge was y=511 at 320×568 and y=780 at 390×844. No login, persistent profile, actual campaign completion or rewards are implied by this standalone trial. Hosted post-auth redirect must additionally be checked in the deployed Playtest, not inferred from local routing.

**Validations:** frontend formatting, ESLint, TypeScript, FSD; 29 unit cases; product acceptance 7/7 (3 actual API cases and touch/keyboard product + asset budget in Chromium); Chromium battle scenarios tested order changes, outcome, replay, speed, pause, viewport resizing and keeping the server submission count flat on replay. The parent visual review called out leftover knockout shadows, overcrowded numbers and misleading result priority; corrected in the candidate. A full grade for iOS/WebKit is not inferred from Chromium; see the PR Actions run.

**Size:** the original 204,800-byte aggregate limit on runtime code and existing game content is still enforced. Original camp location adds a separate 53,248-byte cap and is fetched only on the camp route (no duplicate retina variant). Actual per-file gzip sum 252,445 B: 200,779 core + 51,666 camp illustration. For comparison Stage 1 was 196,575 B. No runtime framework, external font, CDN or tracking dependency added. Source artwork and screenshots stay out of dist.

**Independent review follow-up:** added a real touch test for non-overlapping hit rectangles and label hit-testing at 320×568. Both camp encounter arrows now preserve a custom lineup; explicit formation reset remains available. The screenshot above is from the corrected layout.
