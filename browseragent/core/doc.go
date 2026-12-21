// Package core contains browser-agent domain models, pure rules, operation
// orchestration and side-effect ports.
//
// Purity contract: this package must not perform ambient side effects. It must
// not import os, net/http, os/exec or crypto/rand, must not call time.Now/Sleep
// or AfterFunc, must not define init functions, must not start goroutines and
// must not run functions in package-level variable initializers. Every
// side-effect dependency is declared as an interface in ports.go and supplied
// explicitly to Service via Deps. Constructors only store dependencies; effects
// happen only when an operation method is explicitly called.
package core
