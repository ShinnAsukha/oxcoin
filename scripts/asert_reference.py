"""
OXCoin Phase 03 — ASERT (aserti3-2d) Integer Reference Implementation & Monte Carlo DAA Suite
Zero floating-point math in consensus target calculation.
Reference: Bitcoin Cash Node aserti3-2d specification (600s target, 172800s half-life, RBITS=16).
"""

import json
import math
import pathlib
import random
import statistics

ROOT = pathlib.Path(__file__).resolve().parent.parent
TARGET_SPACING = 600
HALF_LIFE = 172800  # 2 days
RBITS = 16
RADIX = 1 << RBITS
MAX_BITS = 0x1D00FFFF
POW_LIMIT = (1 << 224) - 1


def compact_to_target(bits: int) -> int:
    exp = bits >> 24
    mant = bits & 0x007FFFFF
    if exp <= 3:
        return mant >> (8 * (3 - exp))
    return mant << (8 * (exp - 3))


def target_to_compact(target: int) -> int:
    if target <= 0:
        return 0
    nbytes = (target.bit_length() + 7) // 8
    if nbytes <= 3:
        compact = (target & 0xFFFFFF) << (8 * (3 - nbytes))
    else:
        compact = (target >> (8 * (nbytes - 3))) & 0xFFFFFF
    if compact & 0x00800000:
        compact >>= 8
        nbytes += 1
    return compact | (nbytes << 24)


def aserti3_2d(ref_target: int, time_diff: int, height_diff: int, pow_limit: int = POW_LIMIT) -> int:
    """
    Exact integer-only aserti3-2d calculation (zero floats):
    exponent = ((time_diff - TARGET_SPACING * (height_diff + 1)) * RADIX) // HALF_LIFE
    """
    assert ref_target > 0
    exponent = ((time_diff - TARGET_SPACING * (height_diff + 1)) * RADIX) // HALF_LIFE
    shifts = exponent >> RBITS
    frac = exponent - (shifts * RADIX)
    assert 0 <= frac < RADIX

    # Cubic polynomial approximation of 2^(frac/RADIX) scaled by RADIX
    factor = (
        65536
        + (
            (195766423245049 * frac + 971821376 * frac * frac + 5127 * frac * frac * frac + (1 << 47))
            >> 48
        )
    )
    next_target = ref_target * factor

    if shifts < 0:
        next_target >>= -shifts
    else:
        next_target <<= shifts

    next_target >>= RBITS
    if next_target == 0:
        return 1
    if next_target > pow_limit:
        return pow_limit
    return next_target


def run_monte_carlo(name: str, phases: list[tuple[int, float]], seed: int = 42) -> dict:
    rng = random.Random(seed)
    anchor_target = compact_to_target(0x1E0377AE)
    current_target = anchor_target
    t = 0
    intervals = []
    diffs = []
    height = 0

    for nblocks, hr_mult in phases:
        for _ in range(nblocks):
            rel_diff = anchor_target / current_target
            mean_dt = (TARGET_SPACING * rel_diff) / max(0.01, hr_mult)
            dt = max(1, int(round(rng.expovariate(1.0 / mean_dt))))
            t += dt
            height += 1
            intervals.append(dt)
            diffs.append(rel_diff)
            current_target = aserti3_2d(anchor_target, t, height - 1, pow_limit=anchor_target * 1000)

    intervals_sorted = sorted(intervals)
    p95 = intervals_sorted[int(0.95 * len(intervals_sorted))]
    p99 = intervals_sorted[int(0.99 * len(intervals_sorted))]
    return {
        "scenario": name,
        "blocks": height,
        "total_days": round(t / 86400.0, 2),
        "avg_interval_s": round(statistics.mean(intervals), 1),
        "median_interval_s": round(statistics.median(intervals), 1),
        "p95_interval_s": p95,
        "p99_interval_s": p99,
        "final_rel_difficulty": round(diffs[-1], 4),
    }


def main():
    # 1. Verify integer reference vectors (zero drift, 2x slower, 2x faster)
    ref = compact_to_target(0x1C00FFFF)
    t_steady = aserti3_2d(ref, 600, 0)
    assert abs(t_steady - ref) <= 1, f"steady mismatch: {t_steady} vs {ref}"
    t_double_time = aserti3_2d(ref, 600 + HALF_LIFE, 0)
    assert abs(t_double_time - ref * 2) <= 2, f"half-life +2x mismatch"
    t_half_time = aserti3_2d(ref, 600 - HALF_LIFE, 0)
    assert abs(t_half_time - ref // 2) <= 2, f"half-life /2 mismatch"

    scenarios = [
        ("stable_1x", [(500, 1.0)]),
        ("spike_10x_then_90pct_drop", [(300, 10.0), (300, 1.0)]),
        ("spike_100x_then_99pct_drop", [(200, 100.0), (400, 1.0)]),
        ("sudden_50pct_drop", [(200, 1.0), (300, 0.5)]),
        ("intermittent_miners", [(100, 1.0), (100, 0.2), (100, 2.0), (100, 0.5)]),
    ]
    results = [run_monte_carlo(name, ph) for name, ph in scenarios]

    out = {"reference_vectors": "PASS", "scenarios": results}
    (ROOT / "reports" / "DAA_COMPARISON.json").write_text(json.dumps(out, indent=2), encoding="utf-8")
    print(json.dumps(out, indent=2))


if __name__ == "__main__":
    main()
