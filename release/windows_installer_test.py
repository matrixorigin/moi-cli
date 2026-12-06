"""Native Windows channel installer rendering and safety tests."""
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from windows_installer import render_windows


HTTPS_ORIGIN = "https://downloads.example.test"
LOOPBACK_ORIGIN = "http://127.0.0.1:43123"


def manifest(origin):
    return {
        "client_config": {"astra_url": origin},
        "compatibility_reference": "contract-v1",
        "platforms": {
            "windows-amd64": {
                "components": {
                    "moi-cli": {
                        "url": origin + "/components/moi-cli/1.0.0/windows-amd64.tar.gz",
                        "sha256": "a" * 64,
                        "size": 128,
                    }
                }
            }
        },
    }


class WindowsInstallerTests(unittest.TestCase):
    def test_https_bootstrap_uses_managed_update(self):
        script = render_windows(manifest(HTTPS_ORIGIN), HTTPS_ORIGIN + "/channels/qa.json").decode()
        for marker in (
            "AllowAutoRedirect = $false",
            "[Net.SecurityProtocolType]::Tls12",
            "[System.Security.Cryptography.SHA256]::Create()",
            "$sha256.ComputeHash($hashStream)",
            "DoNotExpandEnvironmentNames",
            "[Microsoft.Win32.RegistryValueKind]::ExpandString",
            "SendMessageTimeout",
            "moi-cli.exe",
            "moi-cli update install",
            '"--channel", \'https://downloads.example.test/channels/qa.json\'',
            '"--compatibility", \'contract-v1\'',
            'if ($AllowLoopbackHttp) { $updateArgs += "--allow-loopback-http" }',
        ):
            self.assertIn(marker, script)
        self.assertNotIn("Get-FileHash", script)
        self.assertNotIn('[Environment]::SetEnvironmentVariable("Path"', script)
        self.assertNotIn('[Environment]::GetEnvironmentVariable("Path", "User")', script)

    def test_loopback_requires_explicit_opt_in(self):
        channel = LOOPBACK_ORIGIN + "/channels/qa.json"
        with self.assertRaises(ValueError):
            render_windows(manifest(LOOPBACK_ORIGIN), channel)
        script = render_windows(manifest(LOOPBACK_ORIGIN), channel, allow_loopback=True).decode()
        self.assertIn(LOOPBACK_ORIGIN, script)
        self.assertIn('if ($AllowLoopbackHttp) { $updateArgs += "--allow-loopback-http" }', script)

    def test_loopback_rejects_unsafe_origins(self):
        for origin in (
            "http://localhost:43123",
            "http://127.0.0.1",
            "http://user@127.0.0.1:43123",
            "http://127.0.0.1:43123.evil",
            "http://127.0.0.1:43123/path?x=1",
            "http://127.0.0.1:43123/path#x",
            "ftp://127.0.0.1:43123",
        ):
            with self.subTest(origin=origin):
                with self.assertRaises(ValueError):
                    render_windows(manifest(origin), origin + "/channels/qa.json", allow_loopback=True)

    def test_loopback_rejects_cross_origin_archive(self):
        changed = manifest(LOOPBACK_ORIGIN)
        changed["platforms"]["windows-amd64"]["components"]["moi-cli"]["url"] = (
            "http://127.0.0.1:43124/components/moi-cli/1.0.0/windows-amd64.tar.gz"
        )
        with self.assertRaisesRegex(ValueError, "cross-origin"):
            render_windows(changed, LOOPBACK_ORIGIN + "/channels/qa.json", allow_loopback=True)

    def test_archive_rejects_password_only_userinfo(self):
        changed = manifest(HTTPS_ORIGIN)
        changed["platforms"]["windows-amd64"]["components"]["moi-cli"]["url"] = (
            "https://:secret@downloads.example.test/components/moi-cli/1.0.0/windows-amd64.tar.gz"
        )
        with self.assertRaisesRegex(ValueError, "cross-origin"):
            render_windows(changed, HTTPS_ORIGIN + "/channels/qa.json")

    def test_powershell_syntax_when_available(self):
        shell = shutil.which("pwsh") or shutil.which("powershell")
        if not shell:
            self.skipTest("PowerShell is not installed")
        native = render_windows(manifest(HTTPS_ORIGIN), HTTPS_ORIGIN + "/channels/qa.json")
        with tempfile.TemporaryDirectory(prefix="windows-channel-installer-") as directory:
            path = Path(directory) / "install.ps1"
            path.write_bytes(native)
            quoted = str(path).replace("'", "''")
            command = (
                "$tokens=$null; $errors=$null; "
                f"[System.Management.Automation.Language.Parser]::ParseFile('{quoted}', [ref]$tokens, [ref]$errors) | Out-Null; "
                "if ($errors.Count -gt 0) { $errors | ForEach-Object { Write-Error $_ }; exit 1 }"
            )
            result = subprocess.run([shell, "-NoProfile", "-Command", command],
                                    capture_output=True, text=True, timeout=30)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
