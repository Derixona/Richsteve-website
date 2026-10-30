# RCCU React frontend

This frontend uses the existing Go routes, session cookies, authorization and APIs.
Run commands from the repository root using Node 20.19+ or 22.12+:

```sh
npm ci --prefix frontend/react
npm run build --prefix frontend/react
npm test --prefix frontend/react
```

Run the existing backend from `backend/` using its normal development configuration. Open `/login` or `/` on that same Go origin. All 45 application routes render the React frontend by default. Vite builds into `frontend/static/react/`; the Go server serves these assets and injects authenticated, allowlisted bootstrap data.

No deployment setting is changed by building. The generated output is ignored by Git and built via `npm run build --prefix frontend/react`.

Read `../../REACT_MIGRATION_REPORT.md` for coverage, verification, limitations, and deployment instructions. Never put secrets in Vite variables or frontend source.
