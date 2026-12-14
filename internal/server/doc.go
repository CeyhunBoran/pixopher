// Package server is the `serve` daemon and the engine backend that forwards
// to it (docs/architecture.md#server-mode-pxo-serve). The daemon keeps its
// documents parsed, holds their locks and runs every change through the same
// engine as direct mode, so both modes give the same output.
package server
