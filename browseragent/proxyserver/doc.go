// Package proxyserver implements the browser-agent proxy wire protocol.
//
// It is pure forwarding: it only decodes/encodes core wire envelopes and routes
// typed operations to an injected Backend. It must not read env/files, spawn
// processes, launch browsers or contain local side-effect implementations.
package proxyserver
