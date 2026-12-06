#!/usr/bin/env python3
"""Execute the real Windows channel installer and update/rollback workflow."""
import argparse
from collections import Counter
from contextlib import contextmanager
from datetime import datetime, timedelta, timezone
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import threading

from bundle import version_of
from release_candidate import canonical, digest, package_component, regular_bytes, require_version
from windows_installer import render_windows


@contextmanager
def workspace(path):
    if path is not None:
        path.mkdir(parents=True, exist_ok=False)
        yield path
    else:
        with tempfile.TemporaryDirectory(prefix="windows-channel-e2e-") as directory:
            yield Path(directory)


def component_version(path, prefix):
    output = version_of(path, prefix)
    return require_version(output[len(prefix):].strip())


def run(command, env, timeout):
    result = subprocess.run([str(part) for part in command], env=env, capture_output=True,
                            encoding="utf-8", errors="replace", timeout=timeout)
    if result.returncode != 0:
        raise RuntimeError("command failed: " + " ".join(str(part) for part in command)
                           + "\nstdout:\n" + result.stdout + "\nstderr:\n" + result.stderr)
    return result


def write_channel(public, origin, bundle, manifest_data, sequence):
    now = datetime.now(timezone.utc).replace(microsecond=0)
    channel = {
        "schema": "moi-client-channel-v1",
        "bundle_version": bundle,
        "manifest_url": origin + "/bundles/" + bundle + "/manifest.json",
        "manifest_sha256": digest(manifest_data),
        "sequence": sequence,
        "issued_at": now.isoformat().replace("+00:00", "Z"),
        "expires_at": (now + timedelta(hours=1)).isoformat().replace("+00:00", "Z"),
    }
    path = public / "channels" / "stable.json"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(canonical(channel))
    return channel


def execute(args, root):
    root = root.resolve()
    if os.name != "nt":
        raise ValueError("native Windows execution is required")
    astra = args.astra.resolve()
    edge = args.astra_edge.resolve()
    moi_v1 = args.moi_cli_v1.resolve()
    moi_v2 = args.moi_cli_v2.resolve()
    license_data = regular_bytes(args.license.resolve())
    astra_version = component_version(astra, "astra ")
    if component_version(edge, "astra-edge ") != astra_version:
        raise ValueError("Astra and Edge versions must match")
    versions = {
        "v1": component_version(moi_v1, "moi-cli version "),
        "v2": component_version(moi_v2, "moi-cli version "),
    }
    if versions["v1"] == versions["v2"]:
        raise ValueError("updater fixtures must have different versions")
    shell = shutil.which(args.shell)
    if not shell:
        raise ValueError("requested PowerShell executable is unavailable")

    public = root / "public"
    public.mkdir()
    requests = []

    class Handler(SimpleHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_GET(self):
            requests.append(self.path)
            return super().do_GET()

    server = ThreadingHTTPServer(("127.0.0.1", 0), partial(Handler, directory=str(public)))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        origin = f"http://127.0.0.1:{server.server_port}"
        binaries = {"astra": astra, "astra-edge": edge}
        archives = {}
        for name, binary in binaries.items():
            data = package_component(binary, license_data, component=name, target="windows-amd64")
            key = f"components/{name}/{astra_version}/windows-amd64.tar.gz"
            destination = public / key
            destination.parent.mkdir(parents=True, exist_ok=True)
            destination.write_bytes(data)
            archives[name] = {"version": astra_version, "key": key,
                              "url": origin + "/" + key, "sha256": digest(data), "size": len(data)}

        manifests = {}
        for label, moi in (("v1", moi_v1), ("v2", moi_v2)):
            bundle = "windows-e2e-" + label
            moi_data = package_component(moi, component="moi-cli", target="windows-amd64")
            moi_key = f"components/moi-cli/{versions[label]}/windows-amd64.tar.gz"
            destination = public / moi_key
            destination.parent.mkdir(parents=True, exist_ok=True)
            destination.write_bytes(moi_data)
            components = dict(archives)
            components["moi-cli"] = {"version": versions[label], "key": moi_key,
                                     "url": origin + "/" + moi_key, "sha256": digest(moi_data),
                                     "size": len(moi_data)}
            manifest = {
                "schema": "moi-client-bundle-v1",
                "bundle_version": bundle,
                "compatibility_reference": "contract-1",
                "skill": {"owner": "moi-cli", "delivery": "embedded-export"},
                "client_config": {"astra_url": origin},
                "platforms": {"windows-amd64": {"components": components}},
            }
            data = canonical(manifest)
            manifest_path = public / "bundles" / bundle / "manifest.json"
            manifest_path.parent.mkdir(parents=True, exist_ok=True)
            manifest_path.write_bytes(data)
            manifests[label] = {"document": manifest, "bytes": data, "hash": digest(data),
                                "bundle": bundle}

        channel_url = origin + "/channels/stable.json"
        write_channel(public, origin, "windows-e2e-v1", manifests["v1"]["bytes"], 1)
        installer = root / "install.ps1"
        installer.write_bytes(render_windows(manifests["v1"]["document"], channel_url,
                                             allow_loopback=True))
        install = root / "install"
        skills = root / "skills"
        home = root / "home"
        home.mkdir()
        env = dict(os.environ)
        for name in ("HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"):
            env.pop(name, None)
        env.update({
            "NO_PROXY": "127.0.0.1,localhost",
            "no_proxy": "127.0.0.1,localhost",
            "MOI_AGENT_CALL": "1",
            "MOI_UPDATE_ERROR_DETAIL": "1",
            "MOI_AUTH_DIR": str(root / "auth"),
            "ASTRA_LOCAL_STATE_ROOT": str(root / "state"),
            "MOI_CLI_CONFIG_FILE": str(root / "moi-cli.json"),
            "HOME": str(home),
            "USERPROFILE": str(home),
            "LOCALAPPDATA": str(root / "local-app-data"),
        })
        env.pop("ASTRA_SERVER_URL", None)
        import winreg
        path_sentinel = r"%ASTRA_E2E_HOME%\WindowsApps"
        path_kind_preserved = False
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, "Environment", 0,
                            winreg.KEY_READ | winreg.KEY_WRITE) as user_environment:
            try:
                original_path = winreg.QueryValueEx(user_environment, "Path")
            except FileNotFoundError:
                original_path = None
            probe_path = path_sentinel
            if original_path and original_path[0]:
                probe_path += ";" + original_path[0]
            winreg.SetValueEx(user_environment, "Path", 0, winreg.REG_EXPAND_SZ, probe_path)
            try:
                run([shell, "-NoProfile", "-File", installer, "-Dir", install, "-SkillDir", skills,
                     "-AllowLoopbackHttp"], env, args.timeout)
                current = install / "current"
                written_path, written_kind = winreg.QueryValueEx(user_environment, "Path")
                if written_kind != winreg.REG_EXPAND_SZ:
                    raise AssertionError("installer changed the user PATH registry type")
                original_entries = [entry for entry in probe_path.split(";") if entry]
                written_entries = [entry for entry in written_path.split(";") if entry]
                if written_entries[:len(original_entries)] != original_entries:
                    raise AssertionError("installer changed existing raw PATH entries")
                expected_path = str(current).rstrip("\\").lower()
                path_entries = [entry.rstrip("\\").lower() for entry in written_entries]
                if expected_path not in path_entries:
                    raise AssertionError("installer did not add the managed current directory to the user PATH")
                path_kind_preserved = True
            finally:
                if original_path is None:
                    try:
                        winreg.DeleteValue(user_environment, "Path")
                    except FileNotFoundError:
                        pass
                else:
                    winreg.SetValueEx(user_environment, "Path", 0, original_path[1], original_path[0])

        def verify(label):
            observed = {
                "astra": component_version(current / "astra.exe", "astra "),
                "astra-edge": component_version(current / "astra-edge.exe", "astra-edge "),
                "moi-cli": component_version(current / "moi-cli.exe", "moi-cli version "),
            }
            expected_moi = versions[label]
            if observed["moi-cli"] != expected_moi or observed["astra"] != astra_version or observed["astra-edge"] != astra_version:
                raise AssertionError(f"unexpected active components for {label}: {observed}")
            if not (install / "releases" / manifests[label]["hash"]).is_dir():
                raise AssertionError(f"verified release is missing for {label}")
            return observed

        installed = verify("v1")
        write_channel(public, origin, "windows-e2e-v2", manifests["v2"]["bytes"], 2)
        run([current / "astra.exe", "update"], env, args.timeout)
        updated = verify("v2")
        before_rollback = Counter(path for path in requests if path.endswith(".tar.gz"))
        run([current / "astra.exe", "update", "--rollback"], env, args.timeout)
        rolled_back = verify("v1")
        after_rollback = Counter(path for path in requests if path.endswith(".tar.gz"))
        if after_rollback != before_rollback:
            raise AssertionError("rollback downloaded components instead of using the retained release")
        archive_requests = Counter(path for path in requests if path.endswith(".tar.gz"))
        for name, item in archives.items():
            if archive_requests["/" + item["key"]] != 1:
                raise AssertionError(f"unchanged component was not reused: {name}")
        v2_key = manifests["v2"]["document"]["platforms"]["windows-amd64"]["components"]["moi-cli"]["key"]
        if archive_requests["/" + v2_key] != 1:
            raise AssertionError("updated updater was not downloaded exactly once")
        return {
            "status": "passed",
            "shell": args.shell,
            "astra_version": astra_version,
            "updater_versions": versions,
            "installed": installed,
            "updated": updated,
            "rolled_back": rolled_back,
            "user_path_persisted": True,
            "user_path_kind_preserved": path_kind_preserved,
            "archive_requests": dict(sorted(archive_requests.items())),
            "manifest_sha256": {label: item["hash"] for label, item in manifests.items()},
        }
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=10)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--astra", type=Path, required=True)
    parser.add_argument("--astra-edge", type=Path, required=True)
    parser.add_argument("--moi-cli-v1", type=Path, required=True)
    parser.add_argument("--moi-cli-v2", type=Path, required=True)
    parser.add_argument("--license", type=Path, required=True)
    parser.add_argument("--shell", default="pwsh", choices=("pwsh", "powershell"))
    parser.add_argument("--work-dir", type=Path)
    parser.add_argument("--timeout", type=int, default=300)
    args = parser.parse_args()
    with workspace(args.work_dir) as root:
        try:
            result = execute(args, root)
        except Exception as error:
            (root / "result.json").write_text(json.dumps({"status": "failed", "error": str(error)}, indent=2))
            raise
        (root / "result.json").write_text(json.dumps(result, indent=2, sort_keys=True))
        print(json.dumps(result, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
