# 09 · Deployment guide

Nothing has been deployed, pushed or committed. These are manual steps.

## Requirements

- Go matching `backend/go.mod`. Node is no longer needed to build or run.
- The `frontend/` directory beside `backend/`, as Render checks it out.

## Render

`render.yaml` now has:

```
buildCommand: cd backend && go build -tags netgo -ldflags '-s -w' -o app
startCommand: cd backend && ./app
```

**If the service's build command was set in the Render dashboard rather than through the blueprint, change it there too.** The old command would still work only while `frontend/react` exists, and would fail once it is removed.

Environment variables: no changes. `STATIC_DIR=../frontend/static` is also used to find `../frontend/templates`. `TEMPLATE_DIR` is an optional override and does not need to be set. `REACT_SHELL_PATH` is no longer read and can be deleted.

Database: **no migration is required by this work.** The server still refuses to start if existing migrations are pending, as before.

## Order of operations

1. Review and commit the working tree (it also carries earlier uncommitted work).
2. Then remove React. Run only after step 1, because 13 modified and 10 untracked React files exist nowhere but this disk:
   ```sh
   git rm -r frontend/react frontend/static/react
   git commit -m "Remove the React frontend"
   ```
3. Deploy to a preview service with a non-production database if possible.
4. Smoke test (below). 5. Deploy to production and repeat the smoke test.

## Smoke test after deploying

- `/`, `/about`, `/gallery`, `/apply`, `/login` load with styling and no console errors.
- Refresh on a deep link such as `/admin/students`.
- Log in as each role, then log out.
- Submit one test application, then reject it.
- Use a Paystack **test-mode** payment end to end, including the webhook. This has not been run against Paystack (see `08_TEST_RESULTS.md`).
- Upload one photograph and confirm it arrives in Cloudinary. Not exercised locally.
- Approve one application with a mailbox you control and follow the activation link. Brevo not exercised locally.
- Print a report card and a receipt from Chrome on a real printer or to PDF.

## Rollback

Redeploy the previous commit. No schema changed, so the database needs nothing. With the previous commit, the build command must be the old one, including the npm steps.

## Caching

`/static/js` and `/static/css` are served with `Cache-Control: no-cache`, so browsers revalidate and receive a 304 when unchanged. A deploy reaches everyone on their next page load.
