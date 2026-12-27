# elgo

**Ethereum Execution Layer from scratch, written in Go.**

`elgo` is a clean-room implementation of the Ethereum Execution Layer.  
It aims to be a readable, educational, and eventually fully compliant client focused on the modern post-Merge protocol (currently targeting the **Osaka** hardfork rules).

> **Status: Work in Progress**  
> This repository is under active development. Core components (EVM, state, block validation, transaction types, precompiles) are already functional and pass a growing set of official execution-spec tests, but the project is **not yet production-ready**.

---

## Goals

- Implement the Execution Layer **from first principles** (no geth dependency for the core logic).
- Keep the codebase small, readable, and well-commented.
- Support modern Ethereum features:
  - EIP-1559 base fee
  - Blob transactions (EIP-4844 + later refinements)
  - BLS12-381 precompiles
  - KZG point evaluation
  - System contracts (beacon roots, history storage, withdrawal/consolidation queues)
  - Requests (deposits, withdrawals, consolidations)
  - Typed transactions (legacy, access-list, dynamic-fee, blob, set-code)
- Pass official Ethereum Execution Spec Tests (state tests + blockchain tests).

---

## Project Structure

```
elgo/
├── block/          # Block, Header, Receipt, Bloom
├── cmd/
│   ├── elgo/       # Main binary (placeholder / future node)
│   ├── statetest/  # State test runner
│   └── blocktest/  # Blockchain / block validation test runner
├── core/           # Block processing, gas accounting, consensus rules (Osaka)
├── crypto/         # Keccak-256, secp256k1 signatures / ecrecover
├── evm/            # EVM interpreter, opcodes, memory, stack, precompiles
├── genesis/        # Genesis block / state construction
├── rlp/            # Recursive Length Prefix encoding & decoding
├── state/          # Account state, StateDB, access lists, logs
├── trie/           # Merkle Patricia Trie
├── tx/             # Transaction types & decoding
├── go.mod
└── 
```

### Key Packages

| Package   | Responsibility                                      |
|-----------|-----------------------------------------------------|
| `rlp`     | Full RLP encoder/decoder                            |
| `crypto`  | Keccak-256 + ECDSA (secp256k1)                      |
| `trie`    | Merkle Patricia Trie (hashing + nibble handling)    |
| `state`   | Account model, StateDB, journals, access lists      |
| `tx`      | Legacy + typed transactions (types 0–4)             |
| `block`   | Header, Block, Receipts, Bloom filters              |
| `evm`     | Interpreter, all major opcodes, precompiles         |
| `core`    | `Process()` — full block execution + header checks  |
| `genesis` | Genesis configuration                               |

---

## Features (Current Status)

### EVM
- Stack, memory, storage
- Arithmetic, comparison, bitwise, and control-flow opcodes
- `CALL`, `DELEGATECALL`, `STATICCALL`, `CREATE`, `CREATE2`
- Gas metering (including memory expansion)
- Extensive precompile support:
  - `0x01` – ECRecover
  - `0x02` – SHA256
  - `0x03` – RIPEMD160
  - `0x04` – Identity
  - `0x05` – ModExp
  - `0x06–0x08` – BN254 (add, mul, pairing)
  - `0x09` – BLAKE2f
  - `0x0a` – KZG Point Evaluation (EIP-4844)
  - `0x0b–0x11` – BLS12-381 suite (G1/G2 add, MSM, pairing, map)
  - `0x100` – P-256 signature verification (EIP-7951)

### Transactions
- Type 0 – Legacy
- Type 1 – Access List (EIP-2930)
- Type 2 – Dynamic Fee (EIP-1559)
- Type 3 – Blob (EIP-4844)
- Type 4 – Set Code (EIP-7702)

### Block Processing (`core.Process`)
- Header validation (parent, timestamp, gas limit, base fee, excess blob gas, etc.)
- System contract calls (beacon roots, history storage)
- Transaction execution
- Withdrawals
- Post-execution system contracts (withdrawal queue, consolidations)
- Requests hash verification
- State root, receipts root, logs bloom, and gas used checks

### Testing
- `cmd/statetest` – runs official state tests
- `cmd/blocktest` – runs blockchain / block validation tests

Download the test cases from the official repo

```bash
curl -L -o ../fixtures.tar.gz 'https://github.com/ethereum/execution-specs/releases/download/tests%40v21.0.3/fixtures.tar.gz'
```

Example usage (from `cmd.txt`):

```bash
go run ./cmd/statetest ../eest/fixtures/state_tests/for_osaka
go run ./cmd/blocktest ../eebt/fixtures/blockchain_tests/for_osaka
```

---

## Building & Running

**Requirements**
- Go 1.22+ (go.mod currently targets a recent version)

```bash
git clone https://github.com/Mousticke/elgo.git
cd elgo
go mod tidy
go build ./...
```

Run the test runners against the official execution-spec-tests fixtures (you need to place or clone them next to the repo):

```bash
# State tests
go run ./cmd/statetest /path/to/execution-spec-tests/.../state_tests/for_osaka

# Blockchain tests
go run ./cmd/blocktest /path/to/execution-spec-tests/.../blockchain_tests/for_osaka
```

---

## Dependencies

- [`github.com/holiman/uint256`](https://github.com/holiman/uint256) – fast 256-bit arithmetic
- [`github.com/decred/dcrd/dcrec/secp256k1`](https://github.com/decred/dcrd) – secp256k1
- [`github.com/consensys/gnark-crypto`](https://github.com/Consensys/gnark-crypto) – BLS12-381 & BN254
- [`github.com/crate-crypto/go-eth-kzg`](https://github.com/crate-crypto/go-eth-kzg) – KZG
- `golang.org/x/crypto`

---

## Roadmap / Missing Pieces

- [ ] Full peer-to-peer networking & sync
- [ ] Persistent database backend (currently mostly in-memory)
- [ ] JSON-RPC server
- [ ] Engine API (for Consensus Layer communication)
- [ ] Snapshot / archive mode
- [ ] More extensive fuzzing and differential testing against geth/reth
- [ ] Performance optimisations (parallel tx execution, better caching, etc.)
- [ ] Documentation of every EIP implemented

---

## Design Philosophy

- **Readability first** – the code should be understandable by someone learning the Ethereum protocol.
- **Minimal external dependencies** for the core logic.
- **Close to the Yellow Paper / EIPs** – comments often reference the relevant specifications.
- French comments are present in several places (author preference); English is used for public-facing documentation.

---

## Author

**Akim Benchiha** ([@Mousticke](https://github.com/Mousticke))

---

## License

---

## Contributing

This is currently a personal learning / research project.  
Issues and pull requests are welcome once the core stabilises a bit more.  
Please open an issue first for any significant change.

---

*Built with ☕ and a lot of Yellow Paper reading.*
