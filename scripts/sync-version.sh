#!/usr/bin/env bash
set -euo pipefail

MODE="sync"
if [[ "${1:-}" == "--check" ]]; then
  MODE="check"
elif [[ -n "${1:-}" ]]; then
  echo "Usage: $0 [--check]" >&2
  exit 2
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

python3 - "${ROOT_DIR}" "${MODE}" <<'PYEOF'
import pathlib
import re
import sys

root = pathlib.Path(sys.argv[1])
mode = sys.argv[2]

version_file = root / "VERSION"
if not version_file.is_file():
    print(f"Error: {version_file} not found.", file=sys.stderr)
    sys.exit(1)

version = version_file.read_text(encoding="utf-8").strip()
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?", version):
    print(f"Error: invalid VERSION '{version}' (expected X.Y.Z or X.Y.Z-prerelease).", file=sys.stderr)
    sys.exit(1)

base_version = version.split("-", 1)[0]
win4_version = f"{base_version}.0"

def sub_exact(text: str, pattern: str, repl: str, rel: str, expected_count: int = 1) -> str:
    updated, count = re.subn(pattern, repl, text, flags=re.MULTILINE)
    if count != expected_count:
        raise ValueError(f"{rel}: expected {expected_count} match(es) for {pattern!r}, found {count}")
    return updated

specs = [
    (
        "apps/desktop/build/config.yml",
        lambda t, r: sub_exact(
            t,
            r'^(  version:\s*")[^"]*(")',
            rf'\g<1>{version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/frontend/package.json",
        lambda t, r: sub_exact(
            t,
            r'^(  "version":\s*")[^"]*(")',
            rf'\g<1>{version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/frontend/src/app/core/version.ts",
        lambda t, r: sub_exact(
            t,
            r"^(export const APP_VERSION = ')[^']*(';)",
            rf"\g<1>{version}\g<2>",
            r,
        ),
    ),
    (
        "apps/desktop/build/darwin/Info.plist",
        lambda t, r: sub_exact(
            sub_exact(
                t,
                r'(<key>CFBundleVersion</key>\s*<string>)[^<]*(</string>)',
                rf'\g<1>{version}\g<2>',
                r,
            ),
            r'(<key>CFBundleShortVersionString</key>\s*<string>)[^<]*(</string>)',
            rf'\g<1>{version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/darwin/Info.dev.plist",
        lambda t, r: sub_exact(
            sub_exact(
                t,
                r'(<key>CFBundleVersion</key>\s*<string>)[^<]*(</string>)',
                rf'\g<1>{version}\g<2>',
                r,
            ),
            r'(<key>CFBundleShortVersionString</key>\s*<string>)[^<]*(</string>)',
            rf'\g<1>{version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/windows/info.json",
        lambda t, r: sub_exact(
            sub_exact(
                sub_exact(
                    sub_exact(
                        t,
                        r'("file_version":\s*")[^"]*(")',
                        rf'\g<1>{base_version}\g<2>',
                        r,
                    ),
                    r'("product_version":\s*")[^"]*(")',
                    rf'\g<1>{base_version}\g<2>',
                    r,
                ),
                r'("FileVersion":\s*")[^"]*(")',
                rf'\g<1>{base_version}\g<2>',
                r,
            ),
            r'("ProductVersion":\s*")[^"]*(")',
            rf'\g<1>{base_version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/windows/wails.exe.manifest",
        lambda t, r: sub_exact(
            t,
            r'(<assemblyIdentity\s+type="win32"\s+name="dev\.pendulum\.app"\s+version=")[^"]*(")',
            rf'\g<1>{base_version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/windows/nsis/wails_tools.nsh",
        lambda t, r: sub_exact(
            t,
            r'^(\s*!define\s+INFO_PRODUCTVERSION\s+")[^"]*(")',
            rf'\g<1>{base_version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/windows/msix/template.xml",
        lambda t, r: sub_exact(
            t,
            r'^(\s*Version=")[^"]*(")',
            rf'\g<1>{win4_version}\g<2>',
            r,
        ),
    ),
    (
        "apps/desktop/build/windows/msix/app_manifest.xml",
        lambda t, r: sub_exact(
            t,
            r'^(\s*Version=")[^"]*(")',
            rf'\g<1>{win4_version}\g<2>',
            r,
        ),
    ),
]

mismatched = []
updated = []

for rel, transform in specs:
    path = root / rel
    if not path.is_file():
        print(f"Error: expected manifest file not found: {rel}", file=sys.stderr)
        sys.exit(1)
    original = path.read_text(encoding="utf-8")
    expected = transform(original, rel)
    if expected != original:
        if mode == "check":
            mismatched.append(rel)
        else:
            path.write_text(expected, encoding="utf-8")
            updated.append(rel)

if mode == "check":
    if mismatched:
        print(f"Error: version mismatch against VERSION ({version}):", file=sys.stderr)
        for rel in mismatched:
            print(f"  - {rel}", file=sys.stderr)
        print("Run 'make sync-version' to fix.", file=sys.stderr)
        sys.exit(1)
    print(f"All manifests match VERSION ({version}).")
else:
    if updated:
        print(f"Synced {len(updated)} manifest(s) to VERSION ({version}):")
        for rel in updated:
            print(f"  - {rel}")
    else:
        print(f"All manifests already match VERSION ({version}).")
PYEOF
