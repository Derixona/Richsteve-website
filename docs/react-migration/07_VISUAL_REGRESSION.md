# 07 · Visual regression

## Method

The unmodified React build and the new build ran side by side on the same throwaway database with the same fake data. Chrome captured every route for every role at 1440, 768 and 390 px with reduced motion and light theme: **255 captures each**. Each pair was compared by pixel (a pixel differs if its RGB distance exceeds 60), page height, DOM structure and text.

Final run was against a copy of `frontend/` with `react/` and `static/react/` deleted.

## Result

| Outcome | Captures |
|---|---|
| Identical (under 0.05% of pixels differ, same height) | 228 |
| Intended differences (below) | 21 |
| Small residual differences (below) | 6 |
| **Total** | **255** |

### Small residual differences

Same text and same page height in all six; at most 0.26% of pixels.

| Capture | Difference | Assessment |
|---|---|---|
| `/admin/dashboard` at 390, 768 | 0.26%, 0.13% | Sticky first table column drawn without its row borders |
| `/admin/fees` at 768 | 0.06% | The same glitch, but here on the **React** side |
| `/` at 390, 768 | 0.09%, 0.08% | Edges of rotated sticky-paper cards |
| `/admin-staff/classes` at 768 | 0.05% | Arrow glyphs one pixel apart |

The sticky-column glitch appears on either side depending on the table, which suggests browser rendering noise rather than a layout change. That is an inference from these captures, not a proven cause. It could not be made to disappear and was accepted.

## Intended differences

Seven addresses at three widths. All of these pages were broken in React, so the React screenshot shows an error and the new one shows the working page.

| Address | React showed | Now |
|---|---|---|
| `/teacher/my-class`, `?view=my-class` | Unreadable response error | Class roster |
| `/teacher/publish-results`, `?view=publish-results` | Error, class unresolved | Checklist with class |
| `/teacher/dashboard?view=attendance` | Student page, 403 | Class register |
| `/student/attendance`, `?view=attendance` | Forbidden, empty calendar | Calendar |

## Other known differences

- Empty-looking text differences on `/activate`, `/reset-password`, `/gallery`, `/apply`, `/admin/royalty` and `/admin/emails` are hidden markup in the DOM (for example a form waiting for a token). Pixels match.
- DOM scores slightly under 1 on most portal pages reflect small markup differences such as whitespace in the sidebar. Pixels match.
- Noticeboard: shows "Loading notices…" and then real data, instead of flashing invented notices first (D6).
- Report card dialog now shows the card (D5).

## Not covered by the comparison

| Item | Status |
|---|---|
| Animations and transitions (captures use reduced motion) | NOT TESTED by comparison. CSS is unchanged; the behaviours are ported and some are exercised in journeys |
| Dark theme | NOT TESTED by comparison. Toggle verified working; same CSS |
| Hover states | NOT TESTED by comparison. Same CSS |
| Open dialogs compared against React | NOT TESTED by comparison. Same classes; exercised in journeys |
| Real printer output | NOT TESTED. Print CSS checked by emulating print media |
| Safari and Firefox | NOT TESTED. Chrome only |

Screenshots are in the session scratchpad and were not added to the repository, because they are large and regenerate easily.
