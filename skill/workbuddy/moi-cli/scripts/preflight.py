#!/usr/bin/env python3
"""Read-only MOI readiness checks through the formal CLI; never read credentials."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
from urllib.parse import urlsplit


# Failure reason -> operator-facing guidance. Read-only text; no credentials, no auto-fix.
GUIDANCE = {
    "skill_unreadable": "SKILL.md 不可读：确认安装目录完整且当前用户可读。",
    "skill_metadata_or_references_missing": "缺 skill-version 或 references 目录：安装包不完整，需重新安装。",
    "skill_version_mismatch": "版本与预期不符：核对 metadata.skill-version 与 --expected-version。",
    "cli_missing": "找不到 dev CLI：确认 $HOME/.local/bin/moi-cli-dev 存在，或设置 MOI_DEV_CLI_BIN 为绝对路径。",
    "cli_not_executable": "CLI 无执行权限：检查文件权限后重新安装。",
    "cli_version_unavailable": "CLI 版本无法解析：二进制可能损坏，或不是 moi-cli。",
    "cli_version_not_baseline": "CLI 版本不是本 Skill 的验证基线：示例命令可能缺乏本版合同。"
                                "改用 MOI_DEV_CLI_BIN 指向基线二进制，确认无基线差异后再继续。",
    "cli_baseline_undeclared": "SKILL.md 未声明 verified-cli-version，且未传 --cli-baseline："
                               "无法判断 CLI 是否匹配基线，按未就绪处理。",
    "cli_contract_missing": "CLI 缺必备全局选项：dev CLI 版本过旧，需要 0.4.12 对应基线。",
    "astra_missing": "缺 Astra 辅助程序：设置 MOI_ASTRA_BINARY 为绝对路径，或把 astra 放进 PATH。",
    "astra_not_executable": "Astra 无执行权限：检查文件权限。",
    "astra_helper_path_not_absolute": "Astra 解析成相对路径：MOI_ASTRA_BINARY 必须是绝对路径。",
    "astra_helper_path_mismatch": "ASTRA_BIN 与 MOI_ASTRA_BINARY 指向不同程序，需统一。",
    "login_required_or_expired": "本机登录态过期：请用户自己在终端执行 astra login，不要代跑也不要索取凭证。",
    "endpoint_required": "联网检查必须显式给 -endpoint，不得从登录态或配置推断。",
    "endpoint_invalid": "endpoint 不合法：需 http/https、含主机名、不带账号、query 或 fragment。",
    "workspace_required_no_auto_selection": "未指定 workspace：请用户给出真实 workspace ID，不自动选择、不取列表首项。",
    "discovery_only_no_workspace_selected": "尚未选定工作区：本次只做可见列表发现。"
                                            "把列表交给用户选定后，再带 -workspace-id 重跑工作区层检查；不自动取首项。",
    "workspace_id_invalid": "workspace ID 字符不合法：只允许字母数字下划线连字符。",
    "workspace_not_in_visible_list": "目标 workspace 不在可见列表：确认 ID 或请用户确认成员身份。",
    "workspace_not_active_or_access_not_accepted": "workspace 非 ACTIVE 或访问未被接受：需用户先处理成员状态。",
    "pat_missing": "缺少 API Key：PAT 通道需用户自行提供，不在对话中收集。",
    "authentication_rejected": "认证被拒：检查登录态或 PAT 是否对应这个 endpoint。",
    "permission_denied": "权限不足：请用户确认角色与授权范围，不要本地推断 allow。",
    "endpoint_or_resource_not_found": "端点或资源不存在：核对 endpoint 与资源 ID。",
    "network_or_tls_failed": "网络或 TLS 失败：检查 endpoint 可达性、证书与代理设置。",
    "service_error_response": "服务端 5xx：保留服务端 code/reason，不要改写根因。",
}


def run(argv, timeout):
    """Keep subprocess output in memory only. Reports contain allowlisted facts."""
    try:
        proc = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                text=True, errors="replace", start_new_session=True)
    except OSError:
        return {"reason": "process_start_failed"}, "", ""
    try:
        stdout, stderr = proc.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        proc.communicate()
        return {"reason": "timeout"}, "", ""
    return {"exit_code": proc.returncode}, stdout, stderr


def failure(meta, stdout, stderr, auth):
    # Client-observed categories, not invented server business reasons.
    if "reason" in meta:
        return meta["reason"]
    text = (stdout + "\n" + stderr).lower()
    if "api-key is required" in text:
        return "pat_missing"
    if "credential unavailable" in text:
        return "native_credential_unavailable" if auth == "moi" else "credential_unavailable"
    if "unmarshal product response" in text or "unknown field" in text:
        return "cli_response_decode_failed"
    if "unknown command" in text or "flag provided but not defined" in text:
        return "cli_contract_missing"
    for code, reason in (("errunauthorized", "authentication_rejected"),
                         ("errforbidden", "permission_denied"),
                         ("errnotfound", "endpoint_or_resource_not_found"),
                         ("errapikeyrequired", "pat_missing"),
                         ("errcurrentroleinvalid", "role_configuration_invalid"),
                         ("errworkspacecurrentroleconflict", "role_configuration_conflict")):
        if "[" + code + "]" in text:
            return reason
    for number, reason in ((401, "authentication_rejected"), (403, "permission_denied"),
                           (404, "endpoint_or_resource_not_found"), (405, "method_rejected")):
        if re.search(r"\b(?:http(?: status)?|status(?: code)?)\s*[:=]?\s*" + str(number) + r"\b", text):
            return reason
    if re.search(r"\b(?:http(?: status)?|status(?: code)?)\s*[:=]?\s*5[0-9]{2}\b", text):
        return "service_error_response"
    if any(term in text for term in ("connection refused", "no such host", "certificate verify", "tls handshake")):
        return "network_or_tls_failed"
    return "cli_call_failed"


def executable(path):
    target = Path(path).expanduser().absolute()
    if not target.is_file():
        return str(target), "missing"
    if not os.access(target, os.X_OK):
        return str(target), "not_executable"
    return str(target), "passed"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--online", action="store_true", help="Make read-only Product API calls")
    parser.add_argument("--endpoint", help="Explicit target; never infer from credential/config files")
    parser.add_argument("--workspace-id", help="Previously selected real workspace ID")
    parser.add_argument("--auth", choices=("native", "pat", "both"), default="native")
    parser.add_argument("--timeout", type=float, default=90, help="Per-call seconds, 0 < value <= 120; native refresh may need 75 seconds")
    parser.add_argument("--skill-dir", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--expected-version", help="Package wrapper checks VERSION against this Skill")
    parser.add_argument("--cli-baseline", help="Expected CLI version; overrides metadata.verified-cli-version")
    args = parser.parse_args()
    if not 0 < args.timeout <= 120:
        parser.error("timeout must be greater than zero and at most 120 seconds")
    checks = []

    def add(name, status, reason=None, **facts):
        check = {"check": name, "status": status, **facts}
        if reason:
            check["reason"] = reason
        checks.append(check)

    skill_dir = args.skill_dir.expanduser().absolute()
    version = None
    declared_baseline = None
    try:
        doc = (skill_dir / "SKILL.md").read_text()
        frontmatter = re.match(r"^---\n(.*?)\n---", doc, re.DOTALL)
        meta_block = frontmatter.group(1) if frontmatter else ""
        match = re.search(r"^\s+skill-version:\s*([0-9]+\.[0-9]+\.[0-9]+)\s*$",
                          meta_block, re.MULTILINE)
        version = match.group(1) if match else None
        baseline_match = re.search(r"^\s+verified-cli-version:\s*([0-9A-Za-z.+_-]+)\s*$",
                                   meta_block, re.MULTILINE)
        declared_baseline = baseline_match.group(1) if baseline_match else None
        refs = skill_dir / "references"
        if not version or not refs.is_dir():
            add("skill", "failed", "skill_metadata_or_references_missing")
        elif args.expected_version and version != args.expected_version:
            add("skill", "failed", "skill_version_mismatch")
        else:
            digest = hashlib.sha256()
            for path in sorted(p for p in refs.rglob("*") if p.is_file()):
                digest.update(path.relative_to(refs).as_posix().encode() + b"\0")
                digest.update(path.read_bytes() + b"\0")
            add("skill", "passed", reference_fingerprint=digest.hexdigest()[:16])
    except (OSError, UnicodeError):
        add("skill", "failed", "skill_unreadable")

    cli, cli_status = executable(os.environ.get("MOI_DEV_CLI_BIN") or "~/.local/bin/moi-cli-dev")
    add("cli", cli_status, None if cli_status == "passed" else "cli_" + cli_status, path=cli)
    cli_baseline = args.cli_baseline or declared_baseline
    if cli_status == "passed":
        meta, out, err = run([cli, "-version"], min(args.timeout, 5))
        match = re.fullmatch(r"moi-cli version ([0-9A-Za-z.+_-]+)\s*", out)
        ok = meta.get("exit_code") == 0 and match is not None
        actual_version = match.group(1) if ok else None
        add("cli_version", "passed" if ok else "failed", None if ok else "cli_version_unavailable",
            version=actual_version)
        if not ok:
            add("cli_baseline", "failed", "cli_version_unavailable", expected=cli_baseline)
        elif not cli_baseline:
            add("cli_baseline", "unknown", "cli_baseline_undeclared", version=actual_version)
        elif actual_version == cli_baseline:
            add("cli_baseline", "passed", None, version=actual_version, expected=cli_baseline)
        else:
            add("cli_baseline", "failed", "cli_version_not_baseline",
                version=actual_version, expected=cli_baseline)
        meta, out, err = run([cli, "-help"], min(args.timeout, 5))
        required = ("-endpoint", "-auth", "-workspace-id", "-o", "-no-interactive")
        ok = meta.get("exit_code") == 0 and all(re.search(r"(?m)^\s*" + re.escape(flag) + r"(?:\s|$)", out + err) for flag in required)
        add("cli_global_options", "passed" if ok else "failed", None if ok else "cli_contract_missing")

    # Native moi-cli resolves MOI_ASTRA_BINARY (or astra on PATH), not ASTRA_BIN.
    helper = os.environ.get("MOI_ASTRA_BINARY") or "astra"
    helper_path = shutil.which(helper)
    astra, astra_status = executable(helper_path or helper)
    if args.auth in ("native", "both"):
        if helper_path and not Path(helper_path).is_absolute():
            add("astra_helper_alignment", "failed", "astra_helper_path_not_absolute")
        requested = os.environ.get("ASTRA_BIN")
        if requested:
            requested_path = Path(requested).expanduser().absolute()
            if not helper_path or requested_path.resolve() != Path(helper_path).resolve():
                add("astra_helper_alignment", "failed", "astra_helper_path_mismatch")
        add("astra", astra_status, None if astra_status == "passed" else "astra_" + astra_status, path=astra)
        if astra_status == "passed":
            meta, out, err = run([astra, "auth", "status"], min(args.timeout, 5))
            text = (out + "\n" + err).lower()
            if meta.get("exit_code") == 0 and "signed in to moi" in text:
                add("native_login_hint", "passed", "local_status_only")
            elif "needs to be renewed" in text or "run astra login" in text:
                add("native_login_hint", "failed", "login_required_or_expired")
            else:
                add("native_login_hint", "unknown", meta.get("reason", "login_status_unrecognized"))
    else:
        add("astra", "not_required", "pat_does_not_require_native_login")

    # Login hints are advisory: only a real request proves the selected API path.
    core_ready = all(c["status"] == "passed" for c in checks if c["check"] not in ("native_login_hint", "astra", "astra_helper_alignment"))
    native_tools_ready = astra_status == "passed" and not any(c["check"] == "astra_helper_alignment" and c["status"] != "passed" for c in checks)
    local_ready = core_ready and (args.auth == "pat" or native_tools_ready)
    layers = {"local": "passed" if local_ready else "failed", "native_api": "not_checked",
              "pat_api": "not_checked", "native_workspace": "not_checked", "pat_workspace": "not_checked",
              "native_permissions": "not_checked", "pat_permissions": "not_checked"}
    target = {}
    if args.online:
        valid_endpoint = False
        if args.endpoint:
            try:
                url = urlsplit(args.endpoint)
                valid_endpoint = (url.scheme in ("http", "https") and bool(url.hostname) and
                                  url.username is None and url.password is None and
                                  not url.query and not url.fragment and
                                  not re.search(r"[\s\x00-\x1f]", args.endpoint))
                _ = url.port
            except ValueError:
                valid_endpoint = False
        add("endpoint", "passed" if valid_endpoint else "blocked",
            None if valid_endpoint else ("endpoint_required" if not args.endpoint else "endpoint_invalid"))
        if valid_endpoint:
            target["endpoint"] = args.endpoint
        if args.workspace_id and re.fullmatch(r"[A-Za-z0-9_-]{1,128}", args.workspace_id):
            target["workspace_id"] = args.workspace_id
        elif args.workspace_id:
            add("workspace_selection", "blocked", "workspace_id_invalid")
        else:
            # Discovery is a legitimate first step; selecting a workspace stays the operator's call.
            add("workspace_selection", "not_checked", "discovery_only_no_workspace_selected")

        if core_ready and valid_endpoint:
            for label in (("native", "pat") if args.auth == "both" else (args.auth,)):
                if label == "native" and not native_tools_ready:
                    add("native_api", "blocked", "astra_unavailable")
                    layers["native_api"] = "blocked"
                    continue
                auth = "moi" if label == "native" else "pat"
                base = [cli, "-endpoint", args.endpoint, "-auth", auth, "-o", "-no-interactive"]

                def probe(name, command):
                    meta, out, err = run(base + command, args.timeout)
                    if meta.get("exit_code") != 0:
                        add(name, "failed", failure(meta, out, err, auth), exit_code=meta.get("exit_code"))
                        return None
                    try:
                        value = json.loads(out)
                    except ValueError:
                        add(name, "failed", "cli_response_not_json", **meta)
                        return None
                    if value is None:
                        add(name, "failed", "cli_response_empty", **meta)
                    return value

                # workspace get is an alias; use the real list response to prove discovery.
                data = probe(label + "_api", ["workspace", "list"])
                if data is None:
                    layers[label + "_api"] = "failed"
                    continue
                workspaces = data.get("workspaces") if isinstance(data, dict) else None
                if not isinstance(workspaces, list) or not all(isinstance(w, dict) and isinstance(w.get("id"), str) for w in workspaces):
                    add(label + "_api", "failed", "workspace_response_shape_changed")
                    layers[label + "_api"] = "failed"
                    continue
                layers[label + "_api"] = "passed"
                add(label + "_api", "passed", visible_workspace_count=len(workspaces))
                wid = target.get("workspace_id")
                if not wid:
                    continue
                matches = [w for w in workspaces if w["id"] == wid]
                if len(matches) != 1:
                    add(label + "_workspace", "blocked", "workspace_not_in_visible_list")
                    layers[label + "_workspace"] = "blocked"
                    continue
                access = matches[0].get("access_status")
                state = matches[0].get("status")
                if access not in (None, "", "accepted") or state not in (None, "", "ACTIVE"):
                    add(label + "_workspace", "blocked", "workspace_not_active_or_access_not_accepted")
                    layers[label + "_workspace"] = "blocked"
                    continue
                add(label + "_workspace", "passed", "visible_membership_only")
                layers[label + "_workspace"] = "passed"
                caps = probe(label + "_permissions", ["-workspace-id", wid, "iam", "current-principal-capabilities"])
                if caps is None:
                    layers[label + "_permissions"] = "failed"
                elif (not isinstance(caps, dict) or
                      not isinstance(caps.get("effective_role_id"), str) or not caps["effective_role_id"] or
                      not isinstance(caps.get("capability_version"), str) or not caps["capability_version"] or
                      not isinstance(caps.get("items", []), list)):
                    add(label + "_permissions", "failed", "capability_response_shape_changed")
                    layers[label + "_permissions"] = "failed"
                else:
                    # Do not infer write grants or expose identity/policy payloads.
                    add(label + "_permissions", "passed", "permission_endpoint_readable_only")
                    layers[label + "_permissions"] = "passed"

    problems = [c for c in checks if c["status"] in ("failed", "blocked", "missing", "not_executable", "unknown") and c["check"] != "native_login_hint"]
    login_hint_problem = any(c["check"] == "native_login_hint" and c["status"] != "passed" for c in checks)
    status = ("ready_for_read_checks" if not problems else "needs_attention") if args.online else ("local_ready" if local_ready and not login_hint_problem else "needs_attention")
    result = {"schema_version": 1, "status": status, "skill_version": version,
              "online_requested": args.online, "auth": args.auth, "target": target,
              "layers": layers, "checks": checks,
              "hints": [GUIDANCE[c["reason"]] for c in checks
                        if c.get("reason") in GUIDANCE and c["status"] != "passed"],
              "resolved": {
                  "cli": cli,
                  "cli_source": "MOI_DEV_CLI_BIN" if os.environ.get("MOI_DEV_CLI_BIN")
                  else "default:~/.local/bin/moi-cli-dev",
                  "cli_baseline": cli_baseline or "undeclared",
                  "cli_baseline_source": ("argument:--cli-baseline" if args.cli_baseline
                                          else "skill:metadata" if declared_baseline
                                          else "undeclared"),
                  "astra": astra,
                  "astra_source": "MOI_ASTRA_BINARY" if os.environ.get("MOI_ASTRA_BINARY")
                  else "path:astra",
                  "skill_dir": str(skill_dir),
                  "endpoint": target.get("endpoint", "not_set"),
                  "note": "未指定 -endpoint 时不做任何网络请求；CLI 若带默认端点，通常是本机 dev 网关，"
                          "连 QA 或生产必须显式传入。",
              },
              "limits": ["只证明列出的读取入口；业务动作及其权限仍按目标领域核验。",
                         "未检查的认证通道不推断可用；PAT 检查不证明与 Astra 为同一账号。",
                         "不读取凭据文件，不输出原始响应，不自动登录、选工作区或修改配置。"]}
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0 if status in ("local_ready", "ready_for_read_checks") else 1


if __name__ == "__main__":
    raise SystemExit(main())
