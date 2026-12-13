# Remote Linux validation workflow

## Authority and boundaries

The Mac repository is authoritative. The Debian VM is a validation host, not a GitHub checkout. Transfer only committed candidate refs with a full-history Git bundle. Never push from the VM, configure a GitHub remote there, or change the authoritative Mac branch from the VM.

Use a detached worktree for each independent Linux validation or audit task. Keep task worktrees and evidence in unique paths; do not overwrite or delete earlier evidence. Use `codex exec --sandbox danger-full-access -c 'approval_policy="never"'` only for an explicitly authorized VM task that needs Docker or native Linux access. Read-only tasks should use a read-only sandbox. Do not include credentials in task prompts or logs.

## Established VM repository

Current SSH endpoint (2026-12-13): `k7dev@192.168.1.82`, hostname
`k7-controller`. The earlier address `192.168.1.240` is historical and must
not be used for new validation commands.

The dedicated validation repository is `~/k7-validation-repo`. It was created from a verified bundle for commit `e801e7317f529deeb7a394838575a44f3ba3fa4f` on `stage11-2-distroless-prototype`.

The initial bundle was `/tmp/k7-stage11-2-distroless.bundle`, SHA-256 `3da4357ce24360eccf1dfbaac5c82e71cd215165482f344d70c734717be33ee4`. Its Git bundle verification reported complete history; the remote repository passed `git fsck --full --strict`. The repository checkout is clean at the candidate commit. The validation worktree is `~/k7-validation-worktrees/stage11-2-distroless-e801e73`, detached at that same commit and clean. Its bundle origin is a local bundle path, not GitHub.

## Synchronize a later committed candidate

On the Mac, use a unique bundle filename containing the candidate commit. Require a clean authoritative worktree and verify that the candidate is a commit reachable from the intended branch:

```sh
branch=stage11-2-distroless-prototype
commit=$(git -C "$MAC_REPO" rev-parse "$branch^{commit}")
test -z "$(git -C "$MAC_REPO" status --porcelain)"
bundle="/tmp/k7-validation-${commit}.bundle"
git -C "$MAC_REPO" bundle create "$bundle" "refs/heads/$branch"
git -C "$MAC_REPO" bundle verify "$bundle"
shasum -a 256 "$bundle"
validation_vm_ip=192.168.1.82
remote_bundle_dir=/home/k7dev/k7-validation-bundles
remote_bundle="${remote_bundle_dir}/$(basename "$bundle")"
ssh "k7dev@${validation_vm_ip}" "mkdir -p '$remote_bundle_dir' && test ! -e '$remote_bundle'"
scp "$bundle" "k7dev@${validation_vm_ip}:${remote_bundle}"
```

Store incoming bundles under `~/k7-validation-bundles/`, not `/tmp`: the VM's
`/tmp` is a tmpfs and is cleared by reboot. On the VM, substitute the actual
bundle path and checksum obtained from the Mac. Never overwrite an existing
bundle or worktree; choose a new commit-qualified filename/path if one already
exists.

```sh
repo="$HOME/k7-validation-repo"
bundle="$HOME/k7-validation-bundles/k7-validation-${commit}.bundle"
expected_sha256='<checksum from Mac>'
printf '%s  %s\n' "$expected_sha256" "$bundle" | sha256sum --check
git -C "$repo" bundle verify "$bundle"
git -C "$repo" fetch "$bundle" \
  "refs/heads/$branch:refs/remotes/mac/$branch/$commit"
git -C "$repo" fsck --full --strict
test "$(git -C "$repo" rev-parse "refs/remotes/mac/$branch/$commit^{commit}")" = "$commit"
worktree="$HOME/k7-validation-worktrees/${branch}-${commit}"
test ! -e "$worktree"
git -C "$repo" worktree add --detach "$worktree" "$commit"
test "$(git -C "$worktree" rev-parse HEAD)" = "$commit"
test -z "$(git -C "$worktree" status --porcelain)"
```

For the first setup only, clone the verified bundle with `git clone --no-checkout`, then explicitly check out `refs/remotes/origin/<branch>`; bundle files do not necessarily declare a remote HEAD. Verify the SHA-256 on both hosts, run `git bundle verify` from within a Git repository, run `git fsck --full --strict`, and confirm the exact commit before creating worktrees.

## Run and record a validation task

Give each remote Codex task the exact commit, detached worktree path, image archive SHA-256 and platform manifest/config identities, scope, prohibited actions, acceptance criteria, and a unique evidence directory under `/tmp`. Do not run independent tasks concurrently when they share Docker images, containers, network namespaces, clock state, or a worktree. Validate each report against the command logs and exact image identities before copying evidence to the Mac. Record checksums for transferred evidence.

After validation, retain the worktree and evidence until the audit owner confirms they may be cleaned. Keep source changes, documentation and final acceptance decisions on the Mac; the VM repository is a verification mirror only.
