#!/usr/bin/env python3
"""Tests for the validation worker.

Plain unittest, no third-party test runner: the worker is meant to be runnable
on a machine that has nothing installed but Python and numpy.

    python3 py-worker/test_worker.py
"""

from __future__ import annotations

import json
import math
import re
import subprocess
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))

import worker  # noqa: E402

WORKER_PY = Path(__file__).parent / "worker.py"
CONTRACT_MD = Path(__file__).parent / "CONTRACT.md"

# The PRD 8 reference room.
ROOM = {"lx": 3.0, "ly": 2.7, "lz": 2.63}


def call(request: dict) -> dict:
    """Invoke the worker as a subprocess, exactly as the Go side does."""
    proc = subprocess.run(
        [sys.executable, str(WORKER_PY)],
        input=json.dumps(request),
        capture_output=True,
        text=True,
        timeout=120,
    )
    if proc.returncode != 0:
        raise AssertionError(f"worker exited {proc.returncode}: {proc.stderr}")
    return json.loads(proc.stdout)


class TestEnvelope(unittest.TestCase):
    def test_response_echoes_op_and_request_id(self):
        got = call({"op": "validate.modal", "requestId": "abc-123", "room": ROOM})
        self.assertEqual(got["op"], "validate.modal")
        self.assertEqual(got["requestId"], "abc-123")

    def test_response_states_the_oracle_that_actually_ran(self):
        got = call({"op": "validate.modal", "room": ROOM})
        self.assertIn(got["worker"]["oracle"], ("pyroomacoustics", "independent"))
        self.assertIn(got["worker"]["oracleAvailable"], ("pyroomacoustics", "independent"))

    # The distinction that keeps the provenance honest: pyroomacoustics has no
    # eigenmode API, so a modal census is ALWAYS computed independently, even
    # when the library is installed. Reporting otherwise would attach a
    # third-party provenance to a number no third party produced.
    def test_modal_never_claims_pyroomacoustics_provenance(self):
        got = call({"op": "validate.modal", "room": ROOM})
        self.assertEqual(got["worker"]["oracle"], "independent")

    def test_oracle_is_null_when_no_operation_ran(self):
        got = call({"op": "nope"})
        self.assertIsNone(got["worker"]["oracle"])

    def test_result_and_error_are_mutually_exclusive(self):
        ok = call({"op": "validate.modal", "room": ROOM})
        self.assertIn("result", ok)
        self.assertNotIn("error", ok)

        bad = call({"op": "nope"})
        self.assertIn("error", bad)
        self.assertNotIn("result", bad)

    def test_malformed_input_still_produces_a_response(self):
        proc = subprocess.run(
            [sys.executable, str(WORKER_PY)],
            input="not json at all",
            capture_output=True,
            text=True,
            timeout=60,
        )
        self.assertEqual(proc.returncode, 0, "a malformed request is an application error, not a crash")
        got = json.loads(proc.stdout)
        self.assertEqual(got["error"]["code"], "MALFORMED_REQUEST")

    # An unknown op must fail loudly. Returning an empty result would look like
    # a room with no modes, which is a plausible-looking wrong answer.
    def test_unknown_op_is_rejected_not_ignored(self):
        got = call({"op": "teleport", "room": ROOM})
        self.assertEqual(got["error"]["code"], "UNSUPPORTED_OP")

    # Arrays and objects are unhashable, so they must not reach a set or dict
    # lookup: that would turn a client mistake into an INTERNAL error.
    def test_non_string_op_is_unsupported_not_internal(self):
        for op in ([], ["analyze"], {}, {"name": "analyze"}, 42, True, None):
            with self.subTest(op=op):
                got = call({"op": op, "room": ROOM})
                self.assertNotIn("result", got)
                self.assertEqual(got["error"]["code"], "UNSUPPORTED_OP")
                self.assertIsNone(got["worker"]["oracle"])

    def test_specified_but_unimplemented_ops_say_so(self):
        for op in ("analyze", "compare", "modeField"):
            got = call({"op": op, "room": ROOM})
            self.assertEqual(got["error"]["code"], "UNSUPPORTED_OP", op)
            self.assertIn("CONTRACT.md", got["error"]["message"])

    def test_unknown_request_fields_are_ignored(self):
        # Forward compatibility: adding an optional field on the Go side must
        # not require a lockstep worker deployment.
        got = call({"op": "validate.modal", "room": ROOM, "somethingNew": 42})
        self.assertIn("result", got)


class TestValidation(unittest.TestCase):
    def test_invalid_rooms_are_rejected(self):
        for room in (
            {"lx": 0, "ly": 2.7, "lz": 2.63},
            {"lx": -1, "ly": 2.7, "lz": 2.63},
            {"lx": 3.0, "ly": 2.7},
            {"lx": "three", "ly": 2.7, "lz": 2.63},
        ):
            got = call({"op": "validate.modal", "room": room})
            self.assertEqual(got["error"]["code"], "INVALID_ROOM", room)

    def test_non_positive_fmax_is_rejected(self):
        got = call({"op": "validate.modal", "room": ROOM, "fMaxHz": -5})
        self.assertEqual(got["error"]["code"], "INVALID_PARAM")

    # JSON integers are unbounded, floats are not: one too large to convert is a
    # bad value from the client, not a fault in the worker.
    def test_integer_too_large_for_a_float_is_an_invalid_room(self):
        for axis in ("lx", "ly", "lz"):
            for name, bad in (("positive", 10**400), ("negative", -(10**400))):
                with self.subTest(axis=axis, sign=name):
                    got = call({"op": "validate.modal", "room": {**ROOM, axis: bad}})
                    self.assertNotIn("result", got)
                    self.assertEqual(got["error"]["code"], "INVALID_ROOM")
                    self.assertIn(f"room.{axis}", got["error"]["message"])
                    self.assertLess(len(got["error"]["message"]), 200)

    def test_integer_too_large_for_a_float_is_an_invalid_param(self):
        for key in ("fMaxHz", "speedOfSoundMps"):
            for name, bad in (("positive", 10**400), ("negative", -(10**400))):
                with self.subTest(key=key, sign=name):
                    got = call({"op": "validate.modal", "room": ROOM, key: bad})
                    self.assertNotIn("result", got)
                    self.assertEqual(got["error"]["code"], "INVALID_PARAM")
                    self.assertIn(key, got["error"]["message"])
                    self.assertLess(len(got["error"]["message"]), 200)

    def test_booleans_are_not_accepted_as_numbers(self):
        # bool is a subclass of int in Python; a room of True metres must not
        # silently become a room of 1 metre.
        got = call({"op": "validate.modal", "room": {"lx": True, "ly": 2.7, "lz": 2.63}})
        self.assertEqual(got["error"]["code"], "INVALID_ROOM")


class TestModalOracle(unittest.TestCase):
    """The PRD B4 goldens, computed independently of the Go implementation."""

    def setUp(self):
        self.result = call({"op": "validate.modal", "room": ROOM, "fMaxHz": 300.0,
                            "speedOfSoundMps": 343.0})["result"]

    def test_mode_census_matches_the_prd(self):
        self.assertEqual(self.result["totalModes"], 92)
        self.assertEqual(self.result["counts"], {"axial": 13, "tangential": 42, "oblique": 37})

    def test_first_axials_match_the_prd_within_a_tenth_of_a_hertz(self):
        want = [
            (1, 0, 0, 57.17, "AXIAL"),
            (0, 1, 0, 63.52, "AXIAL"),
            (0, 0, 1, 65.21, "AXIAL"),
            (1, 1, 0, 85.46, "TANGENTIAL"),
        ]
        for i, (nx, ny, nz, f, kind) in enumerate(want):
            m = self.result["modes"][i]
            self.assertEqual((m["nx"], m["ny"], m["nz"]), (nx, ny, nz))
            self.assertAlmostEqual(m["freqHz"], f, delta=0.1)
            self.assertEqual(m["type"], kind)

    def test_the_oblique_mode_named_in_the_prd(self):
        m = next(m for m in self.result["modes"] if (m["nx"], m["ny"], m["nz"]) == (1, 1, 1))
        self.assertAlmostEqual(m["freqHz"], 107.49, delta=0.1)
        self.assertEqual(m["type"], "OBLIQUE")

    # This is the room's defining feature: Ly and Lz are nearly equal, so the Y
    # and Z axials land 2.7% apart and must be audible as one peak.
    def test_y_and_z_axials_are_within_three_percent(self):
        modes = self.result["modes"]
        y, z = modes[1]["freqHz"], modes[2]["freqHz"]
        delta_pct = (z - y) / y * 100
        self.assertAlmostEqual(delta_pct, 2.66, delta=0.05)

    def test_modes_are_sorted_with_a_total_order(self):
        modes = self.result["modes"]
        keys = [(m["freqHz"], m["nx"], m["ny"], m["nz"]) for m in modes]
        self.assertEqual(keys, sorted(keys))

    def test_no_mode_exceeds_fmax(self):
        for m in self.result["modes"]:
            self.assertLessEqual(m["freqHz"], 300.0)

    def test_the_trivial_mode_is_excluded(self):
        for m in self.result["modes"]:
            self.assertNotEqual((m["nx"], m["ny"], m["nz"]), (0, 0, 0))

    # PRD 6 modal sanity: in a cube the axials fall exactly at n*c/(2L).
    def test_cube_axials_are_at_n_c_over_two_l(self):
        res = call({"op": "validate.modal", "room": {"lx": 4.0, "ly": 4.0, "lz": 4.0},
                    "fMaxHz": 200.0, "speedOfSoundMps": 343.0})["result"]
        axials = [m for m in res["modes"] if m["type"] == "AXIAL"]
        for m in axials:
            n = m["nx"] + m["ny"] + m["nz"]
            self.assertAlmostEqual(m["freqHz"], n * 343.0 / 8.0, places=9)
        # Each order appears once per axis.
        orders = [m["nx"] + m["ny"] + m["nz"] for m in axials]
        for n in set(orders):
            self.assertEqual(orders.count(n), 3)


class TestStatisticalOracle(unittest.TestCase):
    """pyroomacoustics implements the SAME statistical model as the Go core, so
    this is a real 1:1 check rather than an order-of-magnitude reference."""

    UNTREATED_ALPHA = [0.029570, 0.023766, 0.029178, 0.026341, 0.023976, 0.031815]

    def setUp(self):
        if not worker.pra_available():
            self.skipTest("pyroomacoustics not installed")

    def test_statistical_check_is_labelled_exact(self):
        got = call({"op": "validate.statistical", "room": ROOM,
                    "meanAbsorption": self.UNTREATED_ALPHA, "speedOfSoundMps": 343.0})
        self.assertEqual(got["worker"]["oracle"], "pyroomacoustics")
        self.assertEqual(got["result"]["comparability"], "exact")

    def test_sabine_and_eyring_match_the_closed_form_to_the_constant(self):
        got = call({"op": "validate.statistical", "room": ROOM,
                    "meanAbsorption": self.UNTREATED_ALPHA, "speedOfSoundMps": 343.0})["result"]
        V = ROOM["lx"] * ROOM["ly"] * ROOM["lz"]
        S = 2 * (ROOM["lx"] * ROOM["ly"] + ROOM["lx"] * ROOM["lz"] + ROOM["ly"] * ROOM["lz"])

        # No systematic difference is expected: since ADR 0015 both sides use
        # Sabine's constant at full precision, 24*ln(10)/c.
        #
        # Tolerance is relative, at 1e-5. Two properties of pyroomacoustics'
        # geometry set the floor, and neither is a disagreement about the
        # formula:
        #   * it stores the room volume as numpy float32 (~7 significant
        #     digits), contributing ~9e-8 relative;
        #   * it derives each wall's area from polygon vertices rather than
        #     multiplying two edge lengths, contributing ~-2.8e-8, then sums
        #     over six walls.
        # Measured worst case across 8 absorption levels and both formulas is
        # 1.09e-6 relative. 1e-5 leaves an order of magnitude of headroom and is
        # still four orders below anything audible; a real formula error would
        # show up at the percent level.
        k = 24 * math.log(10) / 343.0
        for i, a in enumerate(self.UNTREATED_ALPHA):
            want_sabine = k * V / (a * S)
            want_eyring = -k * V / (S * math.log(1 - a))
            self.assertAlmostEqual(got["sabine"][i], want_sabine, delta=1e-5 * want_sabine)
            self.assertAlmostEqual(got["eyring"][i], want_eyring, delta=1e-5 * want_eyring)

        self.assertAlmostEqual(got["expectedBiasPct"], 0.0, places=6)

    # The example in CONTRACT.md is what a worker author builds against, so the
    # bias it advertises must be the one this worker actually reports.
    def test_contract_example_states_the_bias_the_worker_reports(self):
        contract = CONTRACT_MD.read_text(encoding="utf-8")
        section = re.search(r"^### `validate\.statistical`.*?(?=^##)", contract, re.M | re.S)
        self.assertIsNotNone(section, "no validate.statistical section in CONTRACT.md")

        blocks = re.findall(r"^```json\n(.*?)^```", section.group(0), re.M | re.S)
        self.assertEqual(len(blocks), 2, "want an example request and an example response")
        request, response = blocks

        # The response elides arrays with "...", so it is not parsed as JSON. The
        # trailing delimiter rejects a truncated number such as 0.07069...
        stated = re.findall(
            r'"expectedBiasPct"\s*:\s*(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\s*(?=[,}\n])',
            response,
        )
        self.assertEqual(len(stated), 1, "no single numeric expectedBiasPct in the example response")

        got = call(json.loads(request))["result"]
        self.assertAlmostEqual(float(stated[0]), got["expectedBiasPct"], places=6)

    def test_eyring_is_never_longer_than_sabine(self):
        got = call({"op": "validate.statistical", "room": ROOM,
                    "meanAbsorption": self.UNTREATED_ALPHA, "speedOfSoundMps": 343.0})["result"]
        for s, e in zip(got["sabine"], got["eyring"]):
            self.assertLessEqual(e, s)

    def test_absorption_outside_the_open_unit_interval_is_rejected(self):
        for bad in ([0.0] * 6, [1.0] * 6, [0.1, 0.1, 0.1], [-0.1] * 6, ["x"] * 6):
            got = call({"op": "validate.statistical", "room": ROOM, "meanAbsorption": bad})
            self.assertEqual(got["error"]["code"], "INVALID_PARAM", bad)

    def test_integer_too_large_for_a_float_is_rejected_by_index(self):
        for name, bad in (("positive", 10**400), ("negative", -(10**400))):
            with self.subTest(sign=name):
                alpha = [0.1] * 6
                alpha[3] = bad
                got = call({"op": "validate.statistical", "room": ROOM, "meanAbsorption": alpha})
                self.assertNotIn("result", got)
                self.assertEqual(got["error"]["code"], "INVALID_PARAM")
                self.assertIn("meanAbsorption[3]", got["error"]["message"])
                self.assertLess(len(got["error"]["message"]), 200)


class TestRT60Reference(unittest.TestCase):
    def test_rt60_is_labelled_as_a_reference_not_a_check(self):
        got = call({
            "op": "reference.rt60",
            "room": ROOM,
            "meanAbsorption": [0.0296, 0.0357, 0.0292, 0.0263, 0.0240, 0.0298],
            "speedOfSoundMps": 343.0,
        })["result"]
        self.assertEqual(got["comparability"], "order-of-magnitude")
        self.assertIn("not comparable", got["note"].lower())
        self.assertEqual(len(got["rt60"]), 6)

    def test_wrong_band_count_is_rejected(self):
        got = call({"op": "reference.rt60", "room": ROOM, "meanAbsorption": [0.1, 0.2, 0.3]})
        self.assertEqual(got["error"]["code"], "INVALID_PARAM")

    def test_invalid_absorption_values_are_rejected_by_index(self):
        cases = {
            "string": "0.1",
            "boolean true": True,
            "boolean false": False,
            "null": None,
            "array": [0.1],
            "NaN": math.nan,
            "Infinity": math.inf,
            "-Infinity": -math.inf,
            "huge integer": 10**400,
            "huge negative integer": -(10**400),
            "below range": -0.2,
            "above range": 1.5,
        }
        for name, bad in cases.items():
            with self.subTest(name):
                alpha = [0.1] * 6
                alpha[3] = bad
                got = call({"op": "reference.rt60", "room": ROOM, "meanAbsorption": alpha})
                self.assertNotIn("result", got)
                self.assertEqual(got["error"]["code"], "INVALID_PARAM")
                self.assertIn("meanAbsorption[3]", got["error"]["message"])

    def test_closed_interval_endpoints_are_accepted(self):
        for value in (0, 0.0, 1, 1.0):
            with self.subTest(value=value):
                got = call({"op": "reference.rt60", "room": ROOM, "meanAbsorption": [value] * 6})
                self.assertNotIn("error", got)
                self.assertEqual(len(got["result"]["rt60"]), 6)

    def test_fallback_accepts_and_clamps_the_endpoints(self):
        V = ROOM["lx"] * ROOM["ly"] * ROOM["lz"]
        S = 2 * (ROOM["lx"] * ROOM["ly"] + ROOM["lx"] * ROOM["lz"] + ROOM["ly"] * ROOM["lz"])
        for value, effective in ((0, 1e-6), (1, 1.0)):
            with self.subTest(value=value):
                req = {"room": ROOM, "meanAbsorption": [value] * 6}
                result, oracle = worker.op_reference_rt60(req, False)
                self.assertEqual(oracle, "independent")
                self.assertEqual(len(result["rt60"]), 6)
                for got in result["rt60"]:
                    want = 0.161 * V / (effective * S)
                    self.assertAlmostEqual(got, want, delta=1e-12 * want)


class TestUnitLevel(unittest.TestCase):
    """A few direct calls, so a failure points at a function not a subprocess."""

    def test_classify(self):
        self.assertEqual(worker.classify(1, 0, 0), "AXIAL")
        self.assertEqual(worker.classify(1, 1, 0), "TANGENTIAL")
        self.assertEqual(worker.classify(1, 1, 1), "OBLIQUE")

    def test_enumerate_modes_is_deterministic(self):
        a = worker.enumerate_modes(3.0, 2.7, 2.63, 300.0, 343.0)
        b = worker.enumerate_modes(3.0, 2.7, 2.63, 300.0, 343.0)
        self.assertEqual(a, b)
        self.assertEqual(len(a), 92)

    def test_raising_fmax_only_adds_modes(self):
        small = worker.enumerate_modes(3.0, 2.7, 2.63, 200.0, 343.0)
        large = worker.enumerate_modes(3.0, 2.7, 2.63, 400.0, 343.0)
        seen = {(m["nx"], m["ny"], m["nz"]) for m in large}
        for m in small:
            self.assertIn((m["nx"], m["ny"], m["nz"]), seen)


if __name__ == "__main__":
    unittest.main(verbosity=2)
