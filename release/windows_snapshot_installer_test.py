"""Native Windows snapshot installer rendering and publication tests."""
import copy
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import qa_snapshot as snapshot
from release_candidate import COMPONENTS, PUBLIC_URL, canonical, digest
from snapshot_installer import render_windows


IDENTITY = snapshot.snapshot_id("a" * 40, "1234", "1")


def windows_manifest():
    base = snapshot.prefix(IDENTITY)
    components = {}
    for name in COMPONENTS:
        key = f"{base}windows-amd64/{name}.tar.gz"
        components[name] = {
            "key": key,
            "url": f"{PUBLIC_URL}/{key}",
            "sha256": digest(name.encode()),
            "size": 128,
        }
    manifest = {
        "schema": "moi-client-snapshot-v1",
        "snapshot_id": IDENTITY,
        "astra_url": "https://qa.example.test",
        "platforms": {"windows-amd64": {"components": components}},
    }
    shell = b"shell installer"
    manifest["installer"] = {"key": base + "install.sh", "sha256": digest(shell), "size": len(shell)}
    native = render_windows(manifest)
    manifest["windows_installer"] = {"key": base + "install.ps1", "sha256": digest(native), "size": len(native)}
    return manifest, native


class MinimalStore:
    def validate_storage(self):
        pass


class WindowsSnapshotInstallerTests(unittest.TestCase):
    def test_native_components_download_guards_and_launchers(self):
        manifest, native = windows_manifest()
        script = native.decode()
        for executable in ("astra.exe", "astra-edge.exe", "moi-cli.exe"):
            self.assertIn(executable, script)
        for guard in (
            "AllowAutoRedirect = $false",
            "Get-FileHash -Algorithm SHA256 $archive",
            "Snapshot download size mismatch",
            "Unexpected snapshot archive members",
            "New-Item -ItemType Junction",
            "MOI_CLI_CONFIG_FILE",
            "ASTRA_LOCAL_STATE_ROOT",
            "MOI_AUTH_DIR",
            "skill export",
            "ASTRA_ACCESS_TOKEN",
        ):
            self.assertIn(guard, script)
        self.assertNotIn("component astra ", script)
        self.assertEqual(manifest["windows_installer"]["sha256"], digest(native))
        self.assertEqual(manifest["windows_installer"]["size"], len(native))

    def test_invalid_archive_reference_is_rejected(self):
        manifest, _ = windows_manifest()
        for key, value in (("size", 0), ("sha256", "A" * 64), ("url", "https://wrong.example.test/archive")):
            with self.subTest(key=key):
                changed = copy.deepcopy(manifest)
                changed["platforms"]["windows-amd64"]["components"]["astra"][key] = value
                with self.assertRaises(ValueError):
                    render_windows(changed)

    def test_publish_includes_windows_installer_bytes(self):
        manifest, native = windows_manifest()
        shell = b"shell installer"
        with patch.object(snapshot, "assemble", return_value=(manifest, {}, shell)), \
                patch("release_publish.publish_immutable_files", return_value="manifest-sha") as publish:
            returned, sha = snapshot.publish(Path("unused"), {}, MinimalStore())
        self.assertIs(returned, manifest)
        self.assertEqual(sha, "manifest-sha")
        metadata = publish.call_args.args[2]
        self.assertEqual(metadata[manifest["windows_installer"]["key"]], native)
        self.assertEqual(metadata[manifest["installer"]["key"]], shell)
        self.assertEqual(metadata[snapshot.prefix(IDENTITY) + "manifest.json"], canonical(manifest))

    @unittest.skipUnless(shutil.which("pwsh"), "PowerShell is required for syntax validation")
    def test_powershell_syntax(self):
        _, native = windows_manifest()
        with tempfile.TemporaryDirectory(prefix="windows-snapshot-installer-") as directory:
            path = Path(directory) / "install.ps1"
            path.write_bytes(native)
            quoted = str(path).replace("'", "''")
            command = (
                "$tokens=$null; $errors=$null; "
                f"[System.Management.Automation.Language.Parser]::ParseFile('{quoted}', [ref]$tokens, [ref]$errors) | Out-Null; "
                "if ($errors.Count -gt 0) { $errors | ForEach-Object { Write-Error $_ }; exit 1 }"
            )
            result = subprocess.run(["pwsh", "-NoProfile", "-Command", command],
                                    capture_output=True, text=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
