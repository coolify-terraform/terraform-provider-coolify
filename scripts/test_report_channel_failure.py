"""Tests for report-channel-failure.py.

Run with:
    python3 -m unittest scripts.test_report_channel_failure -v
"""

from __future__ import annotations

import importlib.util
import sys
import unittest
from datetime import date
from pathlib import Path

def argparse_namespace(**kwargs: str | list[str]) -> object:
    class Args:
        pass

    args = Args()
    args.result = kwargs.get("result", "success")
    args.step = kwargs.get("step")
    args.run_id = kwargs.get("run_id", "")
    args.head_sha = kwargs.get("head_sha", "")
    args.run_url = kwargs.get("run_url", "")
    args.today = kwargs.get("today", "")
    return args


_SCRIPT = Path(__file__).resolve().parent / "report-channel-failure.py"
_spec = importlib.util.spec_from_file_location("report_channel_failure", _SCRIPT)
rcf = importlib.util.module_from_spec(_spec)
sys.modules["report_channel_failure"] = rcf
assert _spec.loader is not None
_spec.loader.exec_module(rcf)


def _snap(**kwargs: object) -> rcf.Snapshot:
    defaults = {
        "today": date(2026, 12, 5),
        "run_id": "47521974651",
        "head_sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "run_url": "https://github.com/coolify-terraform/terraform-provider-coolify/actions/runs/47521974651",
        "result": "failure",
        "failed_steps": ["Extract Coolify tip contract (default branch)"],
    }
    defaults.update(kwargs)
    return rcf.Snapshot(**defaults)  # type: ignore[arg-type]


def _existing(number: int = 1136, **state: object) -> dict[str, object]:
    payload = {
        "first_failed_on": "2026-12-02",
        "last_failed_on": "2026-12-04",
        "consecutive_days": 3,
        "signature": "Extract Coolify tip contract (default branch)",
        "run_id": "46997680833",
        "sha": "bbbbbbbbbbbb",
        "previous_issue": None,
    }
    payload.update(state)
    body = rcf.encode_state(payload) + "\n\nold body\n"
    return {
        "number": number,
        "title": "Coolify Channels red: Extract Coolify tip contract (default branch)",
        "body": body,
    }


class TestFailedSteps(unittest.TestCase):
    def test_failure_outcome_is_the_signature(self) -> None:
        steps = [
            ("Extract Coolify tip contract (default branch)", "failure"),
            ("Extract Coolify preview contract (next branch)", "skipped"),
            ("Check Coolify channels and open, update, or replace issue", "skipped"),
        ]
        self.assertEqual(
            rcf.failed_steps_from(steps, "failure"),
            ["Extract Coolify tip contract (default branch)"],
        )

    def test_skipped_steps_are_not_a_failure(self) -> None:
        steps = [("Extract Coolify tip contract (default branch)", "skipped")]
        self.assertEqual(rcf.failed_steps_from(steps, "success"), [])

    def test_job_failure_without_a_named_step(self) -> None:
        self.assertEqual(rcf.failed_steps_from([], "failure"), [rcf.JOB_NAME])


class TestDecide(unittest.TestCase):
    def test_first_red_opens(self) -> None:
        decision = rcf.decide(_snap(), existing=None)
        self.assertEqual(decision.action, "open")
        self.assertEqual(
            decision.title,
            "Coolify Channels red: Extract Coolify tip contract (default branch)",
        )
        self.assertIn("channel-watch-failure-state", decision.body)
        self.assertIn("coolify-channel", decision.body)
        self.assertNotIn("\u2014", decision.body)

    def test_same_day_same_signature_updates(self) -> None:
        decision = rcf.decide(
            _snap(),
            existing=_existing(last_failed_on="2026-12-05", first_failed_on="2026-12-05"),
        )
        self.assertEqual(decision.action, "update")
        self.assertEqual(decision.consecutive_days, 1)

    def test_later_day_replaces(self) -> None:
        decision = rcf.decide(_snap(), existing=_existing())
        self.assertEqual(decision.action, "replace")
        self.assertEqual(decision.consecutive_days, 4)
        self.assertIn("Previous issue: #1136", decision.body)

    def test_same_run_is_a_noop(self) -> None:
        decision = rcf.decide(
            _snap(),
            existing=_existing(run_id="47521974651", last_failed_on="2026-12-05"),
        )
        self.assertEqual(decision.action, "none")

    def test_green_closes(self) -> None:
        decision = rcf.decide(_snap(result="success", failed_steps=[]), existing=_existing())
        self.assertEqual(decision.action, "close")
        self.assertIn("47521974651", decision.close_comment)

    def test_green_without_an_issue_does_nothing(self) -> None:
        decision = rcf.decide(_snap(result="success", failed_steps=[]), existing=None)
        self.assertEqual(decision.action, "none")

    def test_unknown_result_does_not_close(self) -> None:
        decision = rcf.decide(_snap(result="unknown", failed_steps=[]), existing=_existing())
        self.assertEqual(decision.action, "none")

    def test_failed_step_overrides_a_success_result(self) -> None:
        snap = rcf.build_snapshot(
            argparse_namespace(
                result="success",
                step=["Extract Coolify tip contract (default branch)=failure"],
                run_id="1",
                head_sha="abc",
                run_url="https://example.test/1",
                today="2026-12-05",
            )
        )
        self.assertEqual(snap.result, "failure")
        decision = rcf.decide(snap, existing=None)
        self.assertEqual(decision.action, "open")

    def test_cancelled_does_nothing(self) -> None:
        decision = rcf.decide(
            _snap(result="cancelled", failed_steps=[]),
            existing=_existing(),
        )
        self.assertEqual(decision.action, "none")


class TestApply(unittest.TestCase):
    def test_open_assigns_and_uses_the_failure_label(self) -> None:
        calls: list[list[str]] = []

        def gh(args: list[str]) -> str:
            calls.append(args)
            if args[:2] == ["issue", "create"]:
                return "https://github.com/coolify-terraform/terraform-provider-coolify/issues/1200\n"
            return ""

        decision = rcf.decide(_snap(), existing=None)
        rc = rcf.apply_decision(decision, existing=None, gh=gh, assignee="SebTardif")
        self.assertEqual(rc, 0)
        created = next(c for c in calls if c[:2] == ["issue", "create"])
        self.assertIn("--assignee", created)
        self.assertIn("SebTardif", created)
        labels = [created[i + 1] for i, arg in enumerate(created) if arg == "--label"]
        self.assertEqual(labels, ["channel-watch-failure", "ready"])

    def test_list_uses_the_failure_label(self) -> None:
        calls: list[list[str]] = []

        def gh(args: list[str]) -> str:
            calls.append(args)
            return "[]"

        self.assertIsNone(rcf.find_open_issue(gh))
        listed = calls[0]
        self.assertIn("--label", listed)
        self.assertIn("channel-watch-failure", listed)
        self.assertNotIn("--search", listed)


class TestRunSteps(unittest.TestCase):
    def test_failed_step_name_comes_from_the_run(self) -> None:
        jobs = [
            {
                "name": "Watch channels + tip API",
                "conclusion": "failure",
                "steps": [
                    {"name": "Extract Coolify tip contract (default branch)", "conclusion": "failure"},
                    {"name": "Extract Coolify preview contract (next branch)", "conclusion": "skipped"},
                ],
            },
            {"name": "Report channel failure", "conclusion": "success", "steps": []},
        ]
        self.assertEqual(
            rcf.failed_steps_from_run(jobs),
            ["Extract Coolify tip contract (default branch)"],
        )


class TestCli(unittest.TestCase):
    def test_apply_false_does_not_call_gh(self) -> None:
        def gh(args: list[str]) -> str:
            raise AssertionError(args)

        rc = rcf.main(
            [
                "--result",
                "failure",
                "--step",
                "Extract Coolify tip contract (default branch)=failure",
                "--step",
                "Extract Coolify preview contract (next branch)=skipped",
                "--run-id",
                "47521974651",
                "--today",
                "2026-12-05",
            ],
            gh=gh,
        )
        self.assertEqual(rc, 0)


if __name__ == "__main__":
    unittest.main()
