# OXCoin DAA Simulation Report (`reports/DAA_COMPARISON.json`)

Generated deterministically via `scripts/asert_reference.py` (`seed=42`, `TARGET_SPACING=600s`, `HALF_LIFE=172800s`):

| Scenario | Blocks | Total Days | Avg Interval (s) | P95 (s) | Final Rel Diff |
|---|---|---|---|---|---|
| `stable_1x` | 500 | 3.51 | 606.0 | 1856 | 0.986 |
| `spike_10x_then_90pct_drop` | 600 | 3.46 | 498.4 | 2113 | 1.2857 |
| `spike_100x_then_99pct_drop` | 600 | 3.78 | 544.9 | 2133 | 1.1482 |
| `sudden_50pct_drop` | 500 | 4.71 | 814.5 | 2587 | 0.6491 |
| `intermittent_miners` | 400 | 4.35 | 939.9 | 3674 | 0.5792 |

