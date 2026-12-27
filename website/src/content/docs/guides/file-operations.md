---
title: File operations
description: How superfile copies, moves, deletes, compresses, extracts and opens files.
head:
  - tag: title
    content: File operations | superfile
---

In normal mode, an operation acts on the item under the cursor. In selection mode, copy, cut, delete, compress and copy path act on the selected items. Extract (`ctrl+e`) and open in editor (`e`) still use the item under the cursor. See [which keys work in which mode](/list/hotkey-list#which-keys-work-in-which-mode).

## Create and rename

Press `ctrl+n` and type a name. End it with `/` (`\` on Windows) to create a folder. `docs/notes/todo.txt` creates the missing folders too.

If the name is taken, superfile creates `name(1).ext` instead.

Press `ctrl+r` to rename. If the new name is taken, superfile warns you; press `enter` to replace the existing file. The replaced file goes to the trash. If that is not possible, superfile warns you that the file will be overwritten.

## Copy, cut and paste

`ctrl+c` and `ctrl+x` put items on superfile's own clipboard, shown in the clipboard panel. `ctrl+v` pastes them into the current folder.

- Pasting never overwrites. A name clash makes `name(1).ext`.
- After a copy, the clipboard keeps its items, so you can paste again. After a cut, it is emptied.
- Symlinks are copied as links.

## Delete

`ctrl+d` moves items to the trash. `D` deletes them permanently. Both ask you to confirm.

| System  | Trash                 |
| ------- | --------------------- |
| Linux   | The FreeDesktop trash |
| macOS   | The system Trash      |
| Windows | The Recycle Bin       |

On Linux, the home trash is `$XDG_DATA_HOME/Trash` (usually `~/.local/share/Trash`). On other filesystems, superfile uses `.Trash/<uid>` in a shared trash directory when available, or `.Trash-<uid>` at the root of the mount.

When no trash is available, superfile deletes permanently, and the confirmation says "completely delete". This happens inside a trash folder, on a drive superfile can't write to, and on systems other than the three above.

superfile restores items from the trash only with [undo](#undo-and-redo).

## Compress and extract

`ctrl+a` compresses into a `.zip` file in the current folder. In selection mode, all selected items go into one archive. `photo.jpg` becomes `photo.zip`, and `.env` becomes `.env.zip`.

`ctrl+e` extracts the archive under the cursor into a new folder next to it. `photos.tar.gz` extracts into `photos/`.

| Can extract                                                    | Can't extract yet                 |
| -------------------------------------------------------------- | --------------------------------- |
| `.zip`, `.tar`, `.gz`, `.tar.gz`, `.bz`, `.7z`, `.rar`, `.iso` | `.tar.bz2`, `.tgz`, `.xz`, `.zst` |

## Undo and redo

`ctrl+z` undoes the last file operation, and `ctrl+y` redoes it: create, rename, copy, cut, delete, compress and extract. The history ends when you quit superfile.

- Undo never overwrites an item and never deletes one permanently. Undoing a copy, a new item, an archive or an extraction moves it to the trash.
- If something is in the way, or an item was changed or replaced since, superfile tells you and leaves it alone. Press the key again to try once more. This second try also moves changed items.
- A permanent delete can't be undone. superfile says so before it goes on to older operations.
- On Windows, superfile can't restore items from the Recycle Bin. Restore them there.
- While a file operation is running, superfile refuses to undo or redo and tells you.
- Shell commands aren't part of the history.

## Copy paths

`ctrl+p` copies the paths of the item under the cursor, or of all selected items, to your system clipboard. `c` copies the current folder's path.

On Linux, this needs `wl-copy`, `xclip` or `xsel`. See [Dependencies](/reference/dependencies).

## Progress and errors

The processes panel lists every operation of the session with its progress. Press `p` to focus it. Operations can't be cancelled.

If an item fails, superfile shows an error. Press `enter` to skip it and continue, or `esc` to stop.

## Open files

`enter` opens a file with your system's default application: `xdg-open` on Linux, `open` on macOS. To choose a program per extension, use [`open_with`](/configure/superfile-config#open_with).

`e` opens the item in your [`editor`](/configure/superfile-config#editor), and `E` opens the current folder in your [`dir_editor`](/configure/superfile-config#dir_editor). superfile waits until the editor exits.
