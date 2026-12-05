"""
OXCoin Phase 6 — Difficulty Adjustment Algorithm (DAA) Simulation
Compares Bitcoin 2016-block DAA vs ASERT (Absolutely Scheduled Exponentially Weighted Moving Target)
under a 90% hashrate shock (difficulty cliff) scenario.
"""

import json
import math

TARGET_SPACING = 600.0  # 10 minutes
RETARGET_BLOCKS = 2016
ASERT_HALF_LIFE = 2 * 24 * 3600  # 172,800 seconds (2 days)


def simulate_bitcoin_2016(hashrate_schedule: list[tuple[int, float]]) -> dict:
    difficulty = 1.0
    total_time = 0.0
    max_block_time = 0.0
    blocks = 0
    period_start_time = 0.0

    for count, hr in hashrate_schedule:
        for _ in range(count):
            block_time = (difficulty * TARGET_SPACING) / hr
            total_time += block_time
            if block_time > max_block_time:
                max_block_time = block_time
            blocks += 1
            if blocks % RETARGET_BLOCKS == 0:
                actual_timespan = total_time - period_start_time
                target_timespan = RETARGET_BLOCKS * TARGET_SPACING
                ratio = max(0.25, min(4.0, target_timespan / actual_timespan))
                difficulty *= ratio
                period_start_time = total_time

    return {
        "algorithm": "Bitcoin-2016",
        "blocks": blocks,
        "total_days": round(total_time / 86400.0, 2),
        "max_block_time_min": round(max_block_time / 60.0, 2),
        "final_difficulty": round(difficulty, 4),
    }


def simulate_asert(hashrate_schedule: list[tuple[int, float]]) -> dict:
    anchor_diff = 1.0
    difficulty = 1.0
    total_time = 0.0
    max_block_time = 0.0
    blocks = 0

    for count, hr in hashrate_schedule:
        for _ in range(count):
            block_time = (difficulty * TARGET_SPACING) / hr
            total_time += block_time
            if block_time > max_block_time:
                max_block_time = block_time
            blocks += 1
            # ASERT: diff = anchor_diff * 2^((ideal_time - actual_time) / half_life)
            ideal_time = blocks * TARGET_SPACING
            exponent = (ideal_time - total_time) / ASERT_HALF_LIFE
            exponent = max(-10.0, min(10.0, exponent))
            difficulty = max(0.01, anchor_diff * math.pow(2.0, exponent))

    return {
        "algorithm": "ASERT-2day",
        "blocks": blocks,
        "total_days": round(total_time / 86400.0, 2),
        "max_block_time_min": round(max_block_time / 60.0, 2),
        "final_difficulty": round(difficulty, 4),
    }


def main():
    # Scenario: 100 blocks normal (1.0x), 500 blocks 10x spike, then 90% drop (0.1x of peak = 1.0x? No, drop to 0.1x!)
    # Specifically: 2016 blocks at 10x hashrate (difficulty climbs to 10x), then sudden drop to 0.5x hashrate for 500 blocks.
    schedule = [(2016, 10.0), (500, 0.5)]
    btc_res = simulate_bitcoin_2016(schedule)
    asert_res = simulate_asert(schedule)
    print(json.dumps({"scenario": "10x_spike_then_95pct_drop", "results": [btc_res, asert_res]}, indent=2))


if __name__ == "__main__":
    main()

