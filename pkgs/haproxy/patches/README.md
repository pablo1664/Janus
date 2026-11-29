# HAProxy patches

Janus's own changes to the HAProxy source, as `git format-patch` files
named `NNNN-short-description.patch`, one directory per branch
(`variants.mk`): the same fix is rebased on each branch's code.
`../Dockerfile` applies a branch's patches in order, on both
architectures (`patch -p1 --forward --fuzz=0`), right after the checked
tarball is copied in: a patch that no longer applies exactly - or that a
release already carries - fails the build. That is the cue to drop it
(or rebase it), not to loosen the check.

Each patch is meant for upstream, in the form it is sent: its message says
what it fixes and how. Drop it once every pinned branch (`versions.mk`)
carries the fix. HAProxy's version string is left as upstream's.

| Patch | Branches | Fixes | Upstream |
|---|---|---|---|
| `0001-BUG-MEDIUM-peers-push-no-update-before-the-resync-is-finished.patch` | 3.4, 3.2, 3.0 | A new process taking over at a reload counts from zero until its lesson comes, and pushed those small values to the remote peers; a peer counting the same key meanwhile pushed its bump of the small value back, over the lesson - the key reset for good on every member (#701: 3 of 66 reloads in the lab, 3 of 20 on the box with both peers counting; none in 80 with the patch). Every push now waits until the process has finished its resync. | [haproxy/haproxy#3613](https://github.com/haproxy/haproxy/issues/3613) (2026-11-29), with a standalone reproduction - 3.5-dev14 too; the patch to send to the list depending on the answer |
