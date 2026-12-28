# elgo

**Ethereum Execution Layer from scratch, written in Go.**

`elgo` is a clean-room implementation of the Ethereum Execution Layer.  
It aims to be a readable, educational, and eventually fully compliant client focused on the modern post-Merge protocol (currently targeting the **Osaka** hardfork rules).

> **Status: Work in Progress**  
> This repository is under active development. Core components (EVM, state, block validation, transaction types, precompiles, Engine API, chain management, persistence) are functional and pass a growing set of official execution-spec tests. The project is **not yet production-ready**.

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
- Speak the **Engine API** with a consensus client (Prysm in the local devnet).
- Persist state and blocks (bbolt + on-disk block store).
- Pass official Ethereum Execution Spec Tests (state, blockchain, and Engine API tests).

---

## Project Structure

```
elgo/
├── block/          # Block, Header, Receipt, Bloom
├── chain/          # In-memory / persistent chain, Insert, SetHead, Build
├── cmd/
│   ├── elgo/       # Main binary: genesis + Engine API + JSON-RPC
│   ├── statetest/  # State test runner
│   ├── blocktest/  # Blockchain / block validation test runner
│   ├── enginetest/ # Official Engine API (Osaka) test runner
│   └── devtx/      # Send a sample EIP-1559 transfer on the local devnet
├── core/           # Block processing, gas accounting, consensus rules (Osaka), Build
├── crypto/         # Keccak-256, secp256k1 signatures / ecrecover
├── devnet/         # Docker Compose: elgo + Prysm beacon + validators
├── diskdb/         # Persistent trie node store (bbolt)
├── engine/         # Engine API + minimal public eth_ JSON-RPC
├── evm/            # EVM interpreter, opcodes, memory, stack, precompiles
├── genesis/        # Genesis block / state construction
├── rlp/            # Recursive Length Prefix encoding & decoding
├── state/          # Account state, StateDB, access lists, logs, Import
├── store/          # On-disk block / header persistence
├── trie/           # Merkle Patricia Trie
├── tx/             # Transaction types & decoding
├── txpool/         # Simple transaction pool
├── Dockerfile
├── go.mod
└── ...
```

### Key Packages

| Package   | Responsibility                                              |
|-----------|-------------------------------------------------------------|
| `rlp`     | Full RLP encoder/decoder                                    |
| `crypto`  | Keccak-256 + ECDSA (secp256k1)                              |
| `trie`    | Merkle Patricia Trie (hashing + nibble handling)            |
| `state`   | Account model, StateDB, journals, access lists, Import      |
| `tx`      | Legacy + typed transactions (types 0–4)                     |
| `txpool`  | Minimal pool used by `eth_sendRawTransaction` and building  |
| `block`   | Header, Block, Receipts, Bloom filters                      |
| `evm`     | Interpreter, all major opcodes, precompiles                 |
| `core`    | `Process()` / `Build()` — full block execution + header checks |
| `chain`   | Validated block tree, head selection, optional persistence  |
| `diskdb`  | bbolt-backed trie node database with atomic Flush           |
| `store`   | On-disk block/header store                                  |
| `engine`  | Engine API (JWT) + public `eth_*` JSON-RPC                  |
| `genesis` | Genesis configuration                                       |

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

### Block Processing (`core.Process` / `core.Build`)
- Header validation (parent, timestamp, gas limit, base fee, excess blob gas, etc.)
- System contract calls (beacon roots, history storage)
- Transaction execution
- Withdrawals
- Post-execution system contracts (withdrawal queue, consolidations)
- Requests hash verification
- State root, receipts root, logs bloom, and gas used checks
- Block construction for payload building

### Chain & Persistence
- In-memory validated block tree with forkchoice (`SetHead`)
- Optional on-disk mode via `-datadir`:
  - `store` for blocks/headers
  - `diskdb` (bbolt) for trie nodes with atomic flush of root + nodes
- Restore of head and state on restart

### Engine API & JSON-RPC
- Authenticated Engine API (JWT secret):
  - `engine_newPayloadV4`
  - `engine_forkchoiceUpdatedV3`
  - `engine_getPayloadV5`
  - `engine_exchangeCapabilities`
  - `engine_getClientVersionV1`
- Public JSON-RPC (no JWT), currently including:
  - `eth_chainId`, `eth_blockNumber`, `eth_syncing`
  - `eth_getBalance`, `eth_getTransactionCount`
  - `eth_sendRawTransaction`

### Testing
- `cmd/statetest` – official state tests
- `cmd/blocktest` – blockchain / block validation tests
- `cmd/enginetest` – official Engine API (Osaka) tests  
  (`-persistent` exercises the trie-backed path)

Download the test fixtures from the official release:

```bash
curl -L -o ../fixtures.tar.gz \
  'https://github.com/ethereum/execution-specs/releases/download/tests%40v21.0.3/fixtures.tar.gz'

mkdir -p ../eest  && tar -xzf ../fixtures.tar.gz -C ../eest  fixtures/state_tests/for_osaka
mkdir -p ../eebt  && tar -xzf ../fixtures.tar.gz -C ../eebt  fixtures/blockchain_tests/for_osaka
mkdir -p ../eebte && tar -xzf ../fixtures.tar.gz -C ../eebte fixtures/blockchain_tests_engine/for_osaka
```

Example runs:

```bash
go run ./cmd/statetest  ../eest/fixtures/state_tests/for_osaka
go run ./cmd/blocktest  ../eebt/fixtures/blockchain_tests/for_osaka
go run ./cmd/enginetest ../eebte/fixtures/blockchain_tests_engine/for_osaka
go run ./cmd/enginetest -persistent ../eebte/fixtures/blockchain_tests_engine/for_osaka
```

---

## Building & Running

**Requirements**
- Go (see `go.mod`; currently `go 1.27.5`)

```bash
git clone https://github.com/Mousticke/elgo.git
cd elgo
go mod tidy
go build ./...
```

### Standalone node (Engine API + JSON-RPC)

Generate a 32-byte JWT secret (hex):

```bash
openssl rand -hex 32 > jwt.hex
# PowerShell alternative:
# [System.BitConverter]::ToString([System.Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).Replace("-","").ToLower() | Set-Content jwt.hex -NoNewline
```

```bash
# In-memory (no -datadir)
go run ./cmd/elgo -jwt jwt.hex path/to/genesis.json

# With persistence
go run ./cmd/elgo -datadir ./data -jwt jwt.hex -authrpc 127.0.0.1:8551 -rpc 127.0.0.1:8545 path/to/genesis.json
```

Flags:

| Flag        | Default           | Meaning                                      |
|-------------|-------------------|----------------------------------------------|
| `-jwt`      | (required for API)| Path to 32-byte hex JWT secret shared with CL |
| `-authrpc`  | `127.0.0.1:8551`  | Engine API listen address                    |
| `-rpc`      | `127.0.0.1:8545`  | Public JSON-RPC listen address               |
| `-datadir`  | empty (memory)    | Directory for block store + state.db         |

### Local devnet (elgo + Prysm)

A ready-made stack lives under `devnet/`:

- `elgo` as execution client (built from the Dockerfile)
- Prysm beacon-chain + 64 interop validators (fork `fulu`)
- Shared JWT and genesis generation

```bash
# Start (builds elgo, generates JWT + genesis, starts beacon + validators)
docker compose -f devnet/docker-compose.yml up --build

# In another terminal: send a sample 1 ETH transfer (dev key 0x01)
go run ./cmd/devtx

# Tear down and wipe volumes (fresh genesis next time)
docker compose -f devnet/docker-compose.yml down -v
```

Useful restart cycle while developing:

```bash
go test ./...
docker compose -f devnet/docker-compose.yml down -v
docker compose -f devnet/docker-compose.yml up --build -d
go run ./cmd/devtx
docker compose -f devnet/docker-compose.yml restart elgo
docker compose -f devnet/docker-compose.yml logs elgo
```

Public JSON-RPC is exposed on `127.0.0.1:8545`.

---

## Dependencies

- [`github.com/holiman/uint256`](https://github.com/holiman/uint256) – fast 256-bit arithmetic
- [`github.com/decred/dcrd/dcrec/secp256k1`](https://github.com/decred/dcrd) – secp256k1
- [`github.com/consensys/gnark-crypto`](https://github.com/Consensys/gnark-crypto) – BLS12-381 & BN254
- [`github.com/crate-crypto/go-eth-kzg`](https://github.com/crate-crypto/go-eth-kzg) – KZG
- [`go.etcd.io/bbolt`](https://github.com/etcd-io/bbolt) – persistent trie DB
- `golang.org/x/crypto`

---

## Roadmap / Missing Pieces

- [ ] Full peer-to-peer networking & sync
- [x] Persistent database backend (bbolt for tries + block store)
- [x] Minimal JSON-RPC server (`eth_*` subset)
- [x] Engine API (for Consensus Layer communication)
- [ ] Snapshot / archive mode
- [ ] Richer tx pool (replacement, prioritisation, blob support)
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
