// Package local implements all side-effect ports declared by browseragent/core.
//
// Construction contract: New and every component constructor only store
// options/dependencies. They must not read environment variables or files,
// touch the filesystem, start processes or timers, open network connections,
// print output, or launch goroutines. Side effects happen only when a port
// method is explicitly invoked by the caller.
package local
