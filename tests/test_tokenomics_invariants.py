"""
OXCoin Tokenomics & Monetary Policy Integer-Math Invariant Tests.
Verifies Bitcoin Core v32.1 GetBlockSubsidy bit-shift rounding and supply cap.
"""

import unittest

COIN = 100_000_000
INITIAL_SUBSIDY = 50 * COIN
HALVING_INTERVAL = 210_000
COINBASE_MATURITY = 100
EXPECTED_THEORETICAL_MAX_SUPPLY = 2_099_999_997_690_000  # 20,999,999.97690000 OXC


def get_block_subsidy(height: int, halving_interval: int = HALVING_INTERVAL) -> int:
    if height < 0:
        raise ValueError("Height must be non-negative")
    halvings = height // halving_interval
    if halvings >= 64:
        return 0
    return INITIAL_SUBSIDY >> halvings


class TestOXCoinTokenomics(unittest.TestCase):
    def test_initial_subsidy_and_halving_boundaries(self):
        self.assertEqual(get_block_subsidy(0), 50 * COIN)
        self.assertEqual(get_block_subsidy(209_999), 50 * COIN)
        self.assertEqual(get_block_subsidy(210_000), 25 * COIN)
        self.assertEqual(get_block_subsidy(420_000), 12_5000_0000)

    def test_halving_64_overflow_guard(self):
        self.assertEqual(get_block_subsidy(64 * HALVING_INTERVAL), 0)
        self.assertEqual(get_block_subsidy(100 * HALVING_INTERVAL), 0)

    def test_exact_theoretical_max_supply(self):
        total = 0
        for h in range(64):
            subsidy = INITIAL_SUBSIDY >> h
            if subsidy == 0:
                break
            total += subsidy * HALVING_INTERVAL
        self.assertEqual(total, EXPECTED_THEORETICAL_MAX_SUPPLY)
        self.assertLessEqual(total, 21_000_000 * COIN)

    def test_genesis_unspendable_spendable_cap(self):
        spendable_max = EXPECTED_THEORETICAL_MAX_SUPPLY - get_block_subsidy(0)
        self.assertEqual(spendable_max, 2_099_994_997_690_000)


if __name__ == "__main__":
    unittest.main()

