// Package devcontainer parses and serializes devcontainer.json files as
// defined by the Dev Container specification (https://containers.dev).
//
// Design goals:
//
//   - Lossless: properties this library does not understand are preserved
//     verbatim in DevContainer.Extra and survive a parse/serialize round trip.
//   - Honest: Findings reports every property in a parsed file that this
//     library does not fully support, so callers can warn their users
//     instead of silently dropping behavior.
//   - Tool-agnostic: this package only models the file format. It does not
//     talk to Docker and has no opinion on how containers are created.
//
// The vendored JSON schema in schema/ pins the upstream spec revision this
// version of the library was written against; a CI job diffs it against
// upstream so new spec properties cannot go unnoticed.
package devcontainer
