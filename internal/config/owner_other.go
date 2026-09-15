//go:build !unix

package config

import "os"

// fileUID reports no owner: the ownership check only applies where files
// carry a Unix uid.
func fileUID(os.FileInfo) (int, bool) { return 0, false }
