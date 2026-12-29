import importlib.util
import os
from pathlib import Path
import sys
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch


class TableReferenceTests(unittest.TestCase):
    def test_observe_saved_table(self):
        root = Path(__file__).resolve().parents[1]
        for package in (root, root / "workbuddy"):
            with self.subTest(package=package), TemporaryDirectory() as tmp:
                script = package / "moi-cli/scripts/task_run.py"
                spec = importlib.util.spec_from_file_location("task_run", script)
                task = importlib.util.module_from_spec(spec)
                spec.loader.exec_module(task)
                run = Path(tmp) / "run"
                task.init(run, "ws", "https://example.org", "read table")
                cli = Path(tmp) / "moi-cli"
                cli.write_text("""#!/bin/sh
echo '{"items":[{"database_name":"a.b","table_name":"91","table_id":42}]}'
""")
                cli.chmod(0o700)
                for step in ("search", "step"):
                    task.add_step(run, step, "catalog-discovery", "read table", "read", ["table found"], [])
                with patch.dict(os.environ, MOI_DEV_CLI_BIN=str(cli)), patch.dict(sys.modules), \
                     patch.object(sys, "path", [str(script.parent), *sys.path]):
                    sys.modules.pop("record_cli", None)
                    task.invoke(run, "search", "search", ["catalog", "search-data-dashboard-tables"], 5)
                    with self.assertRaisesRegex(ValueError, "database_name and table_name"):
                        task.record_reference(run, "obsolete", "search", "table", "/items/0/table_id")
                    task.record_reference(run, "orders", "search", "table", "/items/0")
                    for flags in (["--table-id", "42"], ["--db-name", "other", "--table-name", "91"],
                                  ["--db-name", "a.b"], ["--db-name", "a.b", "--table-name", "92"]):
                        with self.assertRaisesRegex(ValueError, "identity differs"):
                            task.invoke(run, "step", "lookup", ["catalog", "table-info", *flags], 5,
                                        probe=True, reference="orders")
                    with self.assertRaisesRegex(ValueError, "primary command"):
                        task.invoke(run, "step", "write", ["catalog", "delete-table", "--db-name", "other",
                                                         "--table-name", "91"], 5, reference="orders")
                    lookup = ["catalog", "table-info", "--db-name=a.b", "--table-name", "91"]
                    task.invoke(run, "step", "read", lookup, 5, reference="orders")
                    result = task.invoke(run, "step", "lookup", lookup, 5, probe=True, reference="orders")
                    self.assertEqual(result["exit_code"], 0)
                    self.assertEqual(task.status(run)["references"]["orders"]["table_name"], "91")
