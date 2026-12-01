# HAProxy patches

Janus's own changes to the HAProxy source, as `git format-patch` files
named `NNNN-short-description.patch`, one directory per branch
(`variants.mk`): the same fix is rebased on each branch's code.
`../Dockerfile` applies a branch's patches in order, on both
architectures (`patch -p1 --forward --fuzz=0`), right after the checked
tarball is copied in: a patch that no longer applies exactly - or that a
release already carries - fails the build. That is the cue to drop it
(or rebase it), not to loosen the check.

Each patch is meant for upstream, in the form it is sent - or is
upstream's own fix, carried until a release has it: its message says
what it fixes and how. Drop it once every pinned branch (`versions.mk`)
carries the fix. HAProxy's version string is left as upstream's.

| Patch | Branches | Fixes | Upstream |
|---|---|---|---|
| `0001-BUG-MEDIUM-peers-don-t-push-updates-before-a-reloaded-process-resyncs.patch` | 3.4, 3.2, 3.0 | A new process taking over at a reload counts from zero until its lesson comes, and pushed those small values to the remote peers; a peer counting the same key meanwhile pushed its bump of the small value back, over the lesson - the key reset for good on every member (#701: 3 of 66 reloads in the lab, 3 of 20 on the box with both peers counting). A process started with old ones (`-sf`) now pushes nothing until it has finished its resync; one started on its own pushes at once, as before. | Upstream's own: [3085933](https://github.com/haproxy/haproxy/commit/3085933cd7ad27bcb23f815d463145f386f4129c) in master (2026-12-01, "should be backported to all stable versions"), backported here as is, for [haproxy/haproxy#3613](https://github.com/haproxy/haproxy/issues/3613) (2026-11-29). It is the maintainer's variant of the patch we proposed there: ours also held back a cold start's pushes until the 5 s resync timeout, which broke two of HAProxy's reg-tests. Checked on master with this commit: HAProxy's reg-tests pass, and the issue's reproducer gives 0 resets in 40 reloads (5 in 40 without it). |
