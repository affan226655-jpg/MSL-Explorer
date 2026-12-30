# MSL Explorer

Standalone read-only MSL Scan web UI and API for Mythical System Labs.
No node binary, signer, wallet, database credentials or runtime RPC connection.
All Go dependencies are in the standard library. The public API reads only
a trusted, locally mounted projection. It does not verify consensus itself.

## Build and run

Use Go 1.23 or newer. Build on the serving machine.

```sh
go test ./...
CGO_ENABLED=0 go build -trimpath -o msl-scan ./cmd/scan40
./msl-scan /srv/msl/view "$NETWORK" 127.0.0.1:9401
```

Set NETWORK to the expected 64-character network hash, never the numeric ID.
Use a separate deployment for each network. Install the index.json and
status.json produced by the private [MSL indexer](https://github.com/affan226655-jpg/MSL-Blockchain/blob/main/SCAN40.md)
with atomic renames, original timestamps and read-only access.
There is no fallback to a node when the projection is missing. Keep the
publisher and file transfer channel private and authenticated.

For the signed archive, run the following in a separate copy of the chain
repository after building msl. Copy only the resulting view to the reader.

```sh
./msl scan-archive40 evidence /srv/msl/view
export NETWORK=891403c3ba9438ab0b930019b60e2cc6fe152c1a2bba8d6839348611801d2ad5
```

Open http://127.0.0.1:9401 and search block 10, 68 or 140.
Use ./msl-scan export /srv/msl/view/index.json scan.html for a small
historical offline export. Never interpret archived data as a live balance.
For production, run multiple replicas behind a TLS proxy and deny outbound
connections. The ops40 directory contains Linux service and nginx templates.
The scratch container uses UID 65532 and needs a readable view mounted
read-only. Bind container ports only to a private network.

## Endpoints

GET /v1/status, /v1/metrics, /v1/events, /v1/blocks, /v1/transactions,
/v1/addresses, /v1/validators, /v1/tokens/MSL and /v1/search?q=10.
Amounts use integer strings in units of 0.00000001 MSL. Check status and
indexed_height on every response. Only matching signed history receipts
support the confirmed execution label. Browser tests use playwright-core
and CHROME with cmd/scan40/mobile.test.cjs and an archive URL argument.

### MSLVM sandbox records

The reader accepts optional MSLVM fields from the private indexer. Search for
a transaction by its native hash or signed EVM hash (including 0x). Gas, events,
fees in wei and execution status appear only when the indexer has a matching
checkpoint receipt. Search for a 0x contract address to compare expected runtime
bytecode locally with the indexed runtime. This does not verify source code.
The reader has no signing, RPC forwarding or execution interface.

## Token registry

Open `#registry` or query `/v1/registry` and `/v1/registry/0x…` against snapshots produced by the matching MSL node. The registry reports recognized template deployments and issuer permissions. It does not attest to liquidity, reserves, market value or issuer identity. Gas is always denominated in native MSL. An issuer transfer charge is separate.
