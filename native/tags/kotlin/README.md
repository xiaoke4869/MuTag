# Android tag module (skeleton)

The Android implementation opens a directory tree with
`ACTION_OPEN_DOCUMENT_TREE`, persists the permission, and resolves each audio
document to an fd. The fd is passed to the Rust tag core; keep this detail out
of the Go service.

Planned calls exposed to Go through the native module:

- `PickTree() (treeUri string, err error)`
- `ListAudio(treeUri string) ([]Document, error)`
- `OpenFd(documentUri string, mode string) (int, error)`
- `ReleaseFd(fd int) error`

`Document` carries `uri`, `documentId`, `name`, `size`, `mime`, and `modified`.

Until this module exists, Android is read/play oriented and the desktop path
scanner is the supported flow.
