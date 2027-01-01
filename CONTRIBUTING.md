# Contributing to Pendulum

Thanks for contributing! Keep this page close for local setup and PR
expectations.

## Ways to Contribute

- **Questions & ideas:** Start a thread in [Discussions](./discussions).
- **Bugs & features:** Use the [Issue forms](./issues/new/choose).
- **Code:** Pick an open issue or open one first to discuss your approach.

## Local Setup

Requires **Go 1.26+** and **Node.js 22+**.\
On Linux, you'll also need `libgtk-4-dev` and `libwebkitgtk-6.0-dev`.

```bash
git clone [https://github.com/olinone/pendulum.git](https://github.com/olinone/pendulum.git)
cd pendulum
make dev
```

Common targets:

```bash
make test            # Run Go tests
make test-frontend   # Run frontend tests
make lint            # Run linters
make build-cli       # Build the companion CLI
make build-desktop   # Build the desktop app
```

## Pull Requests

- **One change per PR:** Please keep each pull request focused on a single bug
  fix, feature, or refactor. If you spot something unrelated while working, open
  a separate issue or PR for it.
- **Branch off `main`:** Create a short-lived branch for your change.
- **Link the issue:** Reference the related issue in your PR description (e.g.,
  `Closes #42`).
- **Let CI handle the build checks:** Make sure checks pass before requesting a
  review. Attach screenshots if you changed the UI, and update docs if you
  changed CLI flags, shortcuts, or behavior.
