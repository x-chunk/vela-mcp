# Editing text files

Agents edit Vela files with exact text replacements instead of resending whole
files. The replacement logic lives in Vela (`PATCH /api/v1/content/{path}`,
Vela v0.11.0+, see Vela's `docs/SPEC-edits.md`); this server exposes it as one
tool and adds line-window reads so that a large file can be read in parts.

## Why

Before this change the only way to change content was `replace_file`: read the
whole file, then send all of it back with `expected_revision`. It is disabled by
default, reads are capped at a 32 KiB prefix, so a larger file could not be
edited safely at all, and a text replacement reset `content_type` to
`text/plain`.

## `edit_file` (enabled by default)

```json
{
  "path": "notes/todo.md",
  "expected_revision": 7,
  "edits": [
    { "old_text": "- [ ] deploy", "new_text": "- [x] deploy" },
    { "old_text": "v0.9", "new_text": "v0.10", "replace_all": true }
  ]
}
```

- `path` and `edits` (1–64 items) are required; `old_text` is non-empty and
  must match exactly once unless `replace_all` is true. Edits apply in order,
  all or nothing.
- `expected_revision` is optional but recommended: pass the revision returned
  by `read_file`. Without it, Vela retries a concurrent change on fresh content
  and the exact `old_text` acts as the guard.
- ID, links, metadata and `content_type` are kept. Only UTF-8 text without NUL
  bytes up to Vela's `max_create_bytes` can be edited; symlinks are refused
  with a hint to edit the target.

A concise result is enough to continue without rereading:

```json
{
  "path": "notes/todo.md",
  "revision": 8,
  "size": 1234,
  "changed": true,
  "edits": [
    { "replacements": 1, "start_line": 12, "end_line": 12 },
    { "replacements": 3, "start_line": 2, "end_line": 40 }
  ]
}
```

`response_format="detailed"` returns the full object instead of the
`path`/`revision`/`size` summary.

Failures carry recovery guidance:

| Vela code | Guidance |
| --- | --- |
| `edit_not_found` | Reread the lines around the target and copy `old_text` exactly, including whitespace and line endings |
| `edit_ambiguous` | Add surrounding lines to make `old_text` unique, or set `replace_all`; `details.lines` lists the matches |
| `not_text` | The file is binary; use a download tool |
| `payload_too_large` | The file or the result exceeds `max_create_bytes`; download, edit elsewhere and replace |
| `precondition_failed` | The file changed; reread it and reconsider the edit, do not replay it blindly |
| `is_symlink` | Edit the target path instead |
| `method_not_allowed` | The Vela server is older than v0.11.0 and cannot edit text |

## Line windows in `read_file`

`read_file` accepts `start_line` (1-based, default 1) and `line_count` (1–10000; omitted, as many whole lines as fit `max_bytes`). In this
mode the server streams the file, skips to the window and stops reading as soon
as the window is filled, so a window costs the bytes before it, not the whole
file. Content is returned exactly, without line-number prefixes, so that
`old_text` can be copied from it verbatim.

```json
{
  "path": "notes/todo.md",
  "revision": 7,
  "encoding": "utf-8",
  "content": "…exact lines…",
  "start_line": 100,
  "end_line": 149,
  "next_line": 150,
  "truncated": true
}
```

- `next_line` is null at the end of the file; `total_lines` is reported only
  when the read reached the end.
- `max_bytes` and the HTTP result budget still bound the returned bytes; the
  window ends at the last complete line that fits. A single line longer than the budget is an error
  that points to a download tool.
- Line windows are text only: they are refused with `encoding="base64"`.
- `start_line` past the end of the file is an error that names the line count.

## Approaches considered

| Approach | Result |
| --- | --- |
| Download, replace and upload inside this server | Rejected: the API logic belongs to Vela, and the file would cross the network twice |
| **Vela `PATCH /api/v1/content/{path}`, exposed as `edit_file`** | Accepted |
| Unified diff input | Rejected: agents often get hunk line numbers and context wrong |

## Compatibility

`edit_file` needs Vela v0.11.0 or newer; every other tool keeps working with
older servers. The dependency moves to `go.xchunk.org/vela v0.11.0` and the
integration checks run against that image. The tool count becomes 34
configurable tools, 24 enabled in stdio and 26 in HTTP with transfers.
