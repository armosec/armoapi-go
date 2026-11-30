---
type: feature
status: active
owner: ai-sandbox
scope: repo
---

# HTTP-capture gateway coverage (`armotypes/httpcapture`)

## Purpose

When a pod's AI traffic is redirected through the node's sandbox gateway, the TLS tap's
socket peer is the gateway, not the provider, and the gateway may record the same
transaction. The tap's transaction id has a random part the gateway cannot reproduce, so the
sensor marks a transaction that went through the gateway and carries the keys the backend
needs to pair it with a gateway verdict record.

`coveredBy` means "went through the gateway", a join hint. It does not mean the gateway
recorded the transaction: a connection the gateway passes through without decrypting writes
no verdict record, and the sensor cannot tell the two apart. The backend must keep a covered
fragment that has no matching gateway record.

## Fields

Set once per transaction, and only when the connection went through the gateway: on the
first fragment (request headers, sequence 0), or, when the sensor learned the coverage only
after sending it, on the first fragment stamped afterwards (normally the response headers).
Readers should take the fields from whichever fragment of the transaction carries them. All
are optional: an uncovered fragment omits them.

| Field | Attribute key | Value |
|---|---|---|
| `CoveredBy` | `http.capture.covered_by` (`AttrCoveredBy`) | `gateway` (`CoveredByGateway`) |
| `OrigDstAddress`, `OrigDstPort` | `http.capture.orig_dst_address`, `http.capture.orig_dst_port` | where the pod was connecting to |
| `ConnLocalAddress`, `ConnLocalPort` | `http.capture.conn_local_address`, `http.capture.conn_local_port` | the pod socket's own address and port |

On the fragment carrying them, `ServerAddress`/`ServerPort` hold the original destination, not the
gateway's address. Addresses are in Go `netip` canonical form (IPv4 never IPv6-mapped).

`CoveredBy.Valid()` reports whether a value is one this version knows. Readers treat an
unknown value as uncovered and never drop the fragment for it. A request position (HTTP/2
stream id or HTTP/1.1 ordinal) is not part of the contract: the gateway cannot report one,
so the backend pairs records on the connection plus method, path and a time window.

## Compatibility

Purely additive. Readers that do not know the fields ignore them (JSON and OTLP
attributes alike), and a fragment without them decodes with zero values.

## Producers and consumers

- private-node-agent's TLS tap fills them from the gateway's pinned connection table.
- event-ingester pairs covered fragments with gateway verdict records so a transaction the
  gateway recorded is counted once, and keeps covered fragments with no match (armosec/backend).
