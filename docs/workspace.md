# Terminal workspace

The terminal workspace combines running shells and agent sessions with **Agents**, **Files** and **Git** tabs. Open a file or select a Git comparison to reveal the editor. On smaller screens, switch between the shell and the document using **Terminal** and **Files** alongside the navigator. The right panel button hides the document area. Return to **Files** to reopen your documents. Switching views keeps terminal sessions and unsaved edits in memory.

## Copying terminal text

In a local or SSH terminal, drag to select text and press **Ctrl+Shift+C** to copy it to Windows. When a full-screen application handles the mouse, hold **Shift** while dragging to select text directly in LaraEnv. **Ctrl+C** stays available to interrupt the running command.

On **LaraEnv 0.5.9**, keep **Shift** and the left mouse button held after dragging, press **Ctrl+C**, then release the mouse. This copies the selection before the application receives the mouse release.

Applications such as Claude Code can also send a copy request using OSC 52. The focused terminal accepts UTF-8 text up to 1 MiB. Clipboard reads initiated by a terminal application are ignored.

## Files and Markdown

Choose a project or focus a terminal/agent session to select its effective checkout. Files lists directories before files, including when a large directory requires another page. Expand a directory or enter a relative path to open a document.

Text files open in the editor. Markdown supports source and rendered preview; supported images open in a preview. Tabs identify their project or worktree, so two files named `README.md` in different working copies remain distinct.

Save writes only within the selected workspace and checks the disk revision first. An external change opens a conflict decision rather than silently overwriting it. Closing a dirty document, quitting, or applying an update requires a save/discard/cancel decision. A document can remain open after its terminal exits.

## Git changes

For a quick update, select a project in **Projects**, choose **Git**, check the branch and its upstream, then click **Pull**. You can also add **Git** as a project row shortcut under **Customize actions**. Opening the tab only reads the local repository. The arrows show ahead and behind counts from the last fetch.

**Pull** also appears at the top of **Terminal → Git**. It requires a clean checkout, a configured remote upstream and Git with support for `fetch --porcelain`. Save open files and commit or stash local changes first. LaraEnv fetches the tracked branch and rechecks the checkout before advancing it by fast-forward only. If the branches have diverged, resolve them in the terminal.

Both **Projects → Git** and **Terminal → Git** group changes by folder under **Staged changes** and **Local changes**. Click a file name in Projects to select it or in Terminal to review its diff. Check a folder to select its eligible files and uncheck any exceptions. Shift-click a file checkbox to select a range in display order. Collapsed folders are skipped when selecting a range.

Checkboxes only change the selection. The section button stages or unstages the full selection, including matches hidden by a later search. A notice counts any hidden selections. The **+** button on a folder acts on its checked search results, or all eligible results in that folder when none are checked.

Review **Staged changes**, write a commit message and select **Commit**. A commit includes every staged change in that checkout, including changes hidden by the search filter. If staging touches an open dirty document, choose whether to save first, stage its disk version, or cancel.

**Push** is separate from Commit. Select the remote and destination branch and optionally set it as upstream. Running operations expose progress and cancellation; errors remain visible. Successful operations share a compact summary with expandable history.

Git changes describe the working copy, not ownership by a particular agent. When agents share a checkout, they also share its changes and index. Isolated worktrees keep those separate.
