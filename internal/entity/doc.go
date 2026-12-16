// Package entity is the shared kernel and the aggregates: the types and rules
// that every layer is allowed to depend on.
//
// One file per aggregate, one package for all of them. Aggregates reference
// each other through typed IDs, never through aggregate structs, so the file
// layout stays readable without turning every noun into an import alias.
package entity
