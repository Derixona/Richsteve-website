# 05 · API compatibility

The frontend calls the same endpoints, with the same methods, bodies and field names, as the React build. Modules were ported call by call, and the Go handler test suite passes unchanged in its assertions about these endpoints.

## Changes

| Endpoint | Change | Compatibility |
|---|---|---|
| `GET /student/my-attendance` | Registered before `/student/{id}` | Previously unreachable (always 403), now works |
| `GET /teacher/my-class` | With `Accept: application/json` returns the roster; otherwise the page | Previously the JSON handler was unreachable. Page visits are unchanged |
| `POST /teacher/ca/save` | SQL fixed | Same request and response; previously always 500 |
| `GET /api/notices` | Called with `limit=50`, paged in the browser | Server unchanged |

## Contract notes

- **Session:** HttpOnly cookie from `/login`. The browser stores no token. The `token` in the login response is checked for presence, as before, and not kept.
- **Route guards:** unchanged. `TestPortalPageRequiresTheRouteRoleAndExposesNoSecrets` covers the rendering layer, and the journeys confirm refusals with a real session.
- **`PUT /api/notices/{id}`** is called by Edit notice and does not exist on the server (D10). React hid this behind a false success message; the new page reports the failure.
- **Payment:** `POST /payment/initialize` receives only `fee_type`. The browser sends no amount (verified in a journey).
