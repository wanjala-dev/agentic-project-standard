"""Fetch Swagger UI's files (the swagger-ui-dist npm package) into vendor/swagger-ui/, verified.

    python scripts/swagger_ui.py [dest]      (default: vendor/swagger-ui; scripts/check.sh install runs it)

The version and its integrity hash are pinned below, the one place they live: the tarball's SHA-512 must
equal the npm registry's `dist.integrity` for that version, or nothing is written. The image build runs
this in a build stage (Dockerfile), so the runtime image gets the files and none of the fetching. The
result is gitignored; a matching copy is left alone.

To bump: set VERSION, then INTEGRITY to the output of
    curl -s https://registry.npmjs.org/swagger-ui-dist/<VERSION> | jq -r .dist.integrity
Swagger UI is Apache-2.0; its LICENSE and NOTICE are kept beside the files, and its package.json, so
image scanners (trivy) see the package and version and check them for known vulnerabilities.
"""

import base64
import hashlib
import io
import shutil
import sys
import tarfile
import tempfile
import urllib.request
from pathlib import Path

VERSION = "5.36.0"
INTEGRITY = "sha512-Lt6/Kb0gXmLdiabLhvso4VdJP9V7qJWB0zh0gzeXUV3+CMOTzMmvpJRSXN7EAjfwixwmoi9ezDbLHiexC7lA9A=="
URL = f"https://registry.npmjs.org/swagger-ui-dist/-/swagger-ui-dist-{VERSION}.tgz"
FILES = (
    "swagger-ui-bundle.js",
    "swagger-ui.css",
    "favicon-32x32.png",
    "LICENSE",
    "NOTICE",
    "swagger-ui-bundle.js.LICENSE.txt",
    "package.json",  # names the package and version, so image scanners (trivy) check it for CVEs
)
STAMP = ".pin"  # what a copy was fetched as; a different pin or file list fetches again
PIN = " ".join((INTEGRITY, *FILES))


def fetch(dest: Path) -> None:
    if (dest / STAMP).is_file() and (dest / STAMP).read_text().strip() == PIN:
        return
    with urllib.request.urlopen(URL, timeout=60) as response:  # a fixed https URL
        data = response.read()
    got = "sha512-" + base64.b64encode(hashlib.sha512(data).digest()).decode()
    if got != INTEGRITY:
        sys.exit(f"swagger-ui: INTEGRITY MISMATCH for {URL} (expected {INTEGRITY}, got {got})")
    dest.parent.mkdir(parents=True, exist_ok=True)
    staging = Path(tempfile.mkdtemp(prefix=".swagger-ui-", dir=dest.parent))
    staging.chmod(0o755)  # mkdtemp makes it owner-only; the app may run as another user
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
        for name in FILES:
            member = tar.extractfile(f"package/{name}")
            if member is None:
                sys.exit(f"swagger-ui: package/{name} is not a file in {URL}")
            (staging / name).write_bytes(member.read())
    (staging / ".gitignore").write_text("*\n")  # fetched, never committed
    (staging / STAMP).write_text(PIN + "\n")
    shutil.rmtree(dest, ignore_errors=True)
    staging.rename(dest)
    print(f"  fetched swagger-ui-dist {VERSION} (verified) into {dest}")


if __name__ == "__main__":
    root = Path(__file__).resolve().parent.parent
    fetch(Path(sys.argv[1]) if len(sys.argv) > 1 else root / "vendor" / "swagger-ui")
