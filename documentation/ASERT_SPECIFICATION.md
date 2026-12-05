# OXCoin ASERT-2day Specification (`aserti3-2d`)

- **Reference:** Bitcoin Cash Node `aserti3-2d` (`RBITS = 16`, `RADIX = 65536`)
- **Target Spacing:** `600` seconds
- **Half-Life:** `172,800` seconds (2 days)
- **Arithmetic:** Pure 64-bit/256-bit integer fixed-point cubic polynomial approximation (zero floating-point math).
- **Security Note:** ASERT prevents post-spike difficulty cliffs on low-hashrate launches, but does **not** by itself protect against 51% majority-hashrate attacks.
- **Activation Gate:** Pending C++ consensus patch, differential tests, security review, and explicit user authorization.

