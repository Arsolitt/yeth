// Package yeth hashes application directories and the dependencies between
// them. It is usable both as a reusable library with a public API and, through
// the separate cmd/yeth binary, as a drop-in command-line tool.
//
// Each application is described by a yeth.toml file in its directory. The file
// lists the application's dependencies (other applications, or explicit paths
// to files and directories) and an optional set of exclude patterns that prune
// files and directories from the hash.
//
// Hashing uses a fixed v2 algorithm. Every regular file under an application
// directory is digested with SHA-256; the per-application digest is the
// SHA-256 of its files sorted by their slash-normalized relative path, framed
// as "relative_path NUL file_digest" records; and the final digest is the
// SHA-256 of the string "yeth/v2\n", the per-application digest, and the
// digests of each dependency in declaration order. An application dependency
// contributes the dependency's final digest; a path dependency contributes the
// file digest of a file or the per-application digest of a directory. The
// output is 64 lowercase hex characters.
//
// The library never writes to stdout, stderr, or a global logger. All output
// is returned to the caller as values and errors.
//
// The main entry points are New, which builds an Engine from an Options value,
// Discover, which parses every yeth.toml under the engine root into a Graph,
// and Hashes, which discovers the graph and computes the final digests.
package yeth
