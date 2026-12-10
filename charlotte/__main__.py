from __future__ import annotations

import argparse
import json
import os
import pwd
import sqlite3
import sys
from pathlib import Path
from uuid import uuid4

from .background import DurableLookups, advance_background, prepare_background, view_case
from .domain import Intake, IntakeError, identifier, read_json
from .replay import SCENARIOS, replay
from .site import Site
from .store import CaseStore, RevisionConflict
from .workflow import investigate


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="charlotte", description="唯讀報案調查與合成案例重播")
    parser.add_argument("--config", type=Path, help="部署端設定 JSON")
    commands = parser.add_subparsers(dest="command", required=True)
    for name, help_text in (("investigate", "受理或重試報案"), ("report", "依目前權限讀取案件修訂"),
                            ("advance", "使用原使用者身分推進一輪背景調查")):
        command = commands.add_parser(name, help=help_text)
        command.add_argument("--target", required=True)
        command.add_argument("--case", required=True, dest="case_id")
        if name == "investigate":
            command.add_argument("--code", help="畫面錯誤碼")
            command.add_argument("--at", help="ISO 8601 發生時間")
            command.add_argument("--timezone", help="IANA 時區或 ±HH:MM")
            command.add_argument("--screen", help="選填的畫面名稱")
            command.add_argument("--service", help="選填的服務名稱")
            command.add_argument("--reference", help="選填的畫面參照編號")
            command.add_argument("--select", help="報告中的候選 ID")
            command.add_argument("--no-model", action="store_true", help="只執行確定性流程")
        else:
            command.add_argument("--revision", type=int, help="讀取指定修訂，預設為最新修訂")
    demo = commands.add_parser("replay", help="離線執行合成案例")
    demo.add_argument("scenario", choices=(*SCENARIOS, "all"))
    demo.add_argument("--view", choices=("support", "engineer"), default="engineer")
    return parser


def _intake(args, target, previous: dict | None) -> Intake:
    old = previous["intake"] if previous is not None else {}
    code = args.code if args.code is not None else old.get("code")
    at = args.at if args.at is not None else old.get("reported_at")
    zone = args.timezone if args.timezone is not None else old.get("timezone")
    if not code or not at:
        raise IntakeError("input_required", "新案件須輸入畫面錯誤碼與發生時間")
    clues = {key: getattr(args, key) if getattr(args, key) is not None else old.get(key)
             for key in ("screen", "service", "reference")}
    intake = Intake.create(target, args.case_id, code, at, tz=zone, **clues)
    if previous is not None and (intake.record()["at"], intake.code) != (old["at"], old["code"]):
        raise IntakeError("case_conflict", "此案件已綁定原報案時間與錯誤碼")
    return intake


def _case_command(args) -> dict:
    if not args.config:
        raise IntakeError("config_required", "請提供部署端 --config")
    if not identifier(args.case_id):
        raise IntakeError("invalid_case", "案件識別格式不符")
    def get_site():
        return Site(read_json(args.config), args.config.parent)

    site = get_site()
    principal = pwd.getpwuid(os.getuid()).pw_name
    grant = site.grant(principal, args.target, args.case_id)
    target = site.target(args.target)
    try:
        with CaseStore(site.case_database(), writable=args.command != "report") as store:
            if args.command == "advance":
                advance_background(store, get_site, principal, args.target, args.case_id, args.revision)
                site = get_site()
                grant = site.grant(principal, args.target, args.case_id)
                target = site.target(args.target)
            current = store.get(args.target, args.case_id, getattr(args, "revision", None))
            if args.command != "investigate":
                if current is None:
                    raise IntakeError("case_not_found", "查無指定案件修訂")
                revision, record = current
                return view_case(store, site, target, grant, revision, record, principal=principal)
            revision, old = current if current is not None else (None, None)
            if old is not None:
                target.require_record(old, grant)
            intake = _intake(args, target, old)
            durable = None
            if target.scope.tenant_id is not None:
                durable = DurableLookups(store, target, args.case_id, revision, "rules-" + uuid4().hex)
            with site.resolver(target, grant, principal) as resolver:
                record = investigate(target, grant, intake, site.logs(target), resolver=resolver,
                                     model=None if args.no_model else site.model(target), select=args.select,
                                     durable=durable)
            background = None
            if durable is not None and record["selected"] and not args.no_model and site.background_enabled(args.target):
                background = prepare_background(record, target, grant, site.bindings[args.target], principal,
                                                durable.deadline)
            revision = store.append(record, previous=revision, background=background)
            return view_case(store, site, target, grant, revision, record, principal=principal)
    except FileNotFoundError as error:
        raise IntakeError("case_not_found", "找不到案件資料庫") from error


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    try:
        result = replay(args.scenario, view=args.view) if args.command == "replay" else _case_command(args)
    except (IntakeError, PermissionError, RevisionConflict) as error:
        code = getattr(error, "code", "denied" if isinstance(error, PermissionError) else "revision_conflict")
        print(json.dumps({"error": code, "message": str(error)}, ensure_ascii=False), file=sys.stderr)
        return 2
    except (OSError, ValueError, KeyError, TypeError, sqlite3.Error):
        print(json.dumps({"error": "site_unavailable", "message": "無法讀取站點設定或案件資料庫"}, ensure_ascii=False), file=sys.stderr)
        return 2
    print(json.dumps(result, indent=2, ensure_ascii=False, sort_keys=True, allow_nan=False))
    return 0


if __name__ == "__main__":
    sys.exit(main())
