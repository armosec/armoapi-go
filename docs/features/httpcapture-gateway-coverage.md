---
type: feature
status: active
owner: ai-sandbox
scope: repo
---

# HTTP-capture gateway coverage (`armotypes/httpcapture`)

## Purpose

When a pod's AI traffic is redirected through the node's sandbox gateway, the TLS tap and
the gateway both see the same transaction. The tap's socket peer is then the gateway, not
the provider, and its transaction id has a random part the gateway cannot reproduce. So the
sensor marks a covered transaction itself and carries the keys the backend needs to pair it
with the gateway's verdict record.

## Fields

Set on the first fragment (request headers, sequence 0), and only when the gateway proxied
the transaction. All are optional: an uncovered fragment omits them.

| Field | Attribute key | Value |
|---|---|---|
| `CoveredBy` | `http.capture.covered_by` (`AttrCoveredBy`) | `gateway` (`CoveredByGateway`) |
| `OrigDstAddress`, `OrigDstPort` | `http.capture.orig_dst_address`, `http.capture.orig_dst_port` | where the pod was connecting to |
| `ConnLocalAddress`, `ConnLocalPort` | `http.capture.conn_local_address`, `http.capture.conn_local_port` | the pod socket's own address and port |

On a covered fragment `ServerAddress`/`ServerPort` hold the original destination, not the
gateway's address. Addresses are in Go `netip` canonical form (IPv4 never IPv6-mapped).

`CoveredBy.Valid()` reports whether a value is a known one. A request position (HTTP/2
stream id or HTTP/1.1 ordinal) is not part of the contract: the gateway cannot report one,
so the backend pairs records on the connection plus method, path and a time window.

## Compatibility

Purely additive. Readers that do not know the fields ignore them (JSON and OTLP
attributes alike), and a fragment without them decodes with zero values.

## Producers and consumers

- private-node-agent's TLS tap fills them from the gateway's pinned connection table.
- event-ingester pairs covered fragments with gateway verdict records so a transaction is
  counted once (armosec/backend).
