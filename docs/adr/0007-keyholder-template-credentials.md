# Keyholder template writes need the keyholder's own code

ADR 0001 keeps board actions on the lockee's stored code: a draw, open, or
freeze confirmation is a lockee action, ChastiSafe identifies the keyholder by
the Discord ID linked to the lock, and the keyholder therefore does not need a
Locksmith credential.

That rule does not carry over to templates. A template belongs to the ChastiSafe
account that created it. Creating, editing, or deleting one is a write to the
keyholder's own account, and ChastiSafe authorizes it with the developer code
that owns the account. A lockee's code cannot create or change the keyholder's
templates, and storing the keyholder's code for the lockee would be the wrong
secret in the wrong place.

`/template` therefore requires the caller to run `/login` with their own
ChastiSafe code. Every handler resolves that credential, and every view, edit,
and delete verifies that the template's `KeyholderID` is the caller's
ChastiSafe ID before it shows private fields or writes. A public share post
still uses only the lockee-visible copy.

## Considered options

- **Use the lockee's code for template writes.** Rejected: the account is the
  lockee, so the write either fails or targets the wrong account.
- **Trust Discord permissions or a keyholder role.** Rejected: templates are
  scoped to a ChastiSafe account, not to a Discord server, and the role is per
  lock, not global.
- **Keep template management on chastisafe.com.** Rejected: the creation form
  is the point of the feature, and a keyholder who is already in Discord should
  not have to switch surfaces to make a lock.
- **Store a separate keyholder secret.** Rejected: the existing encrypted
  developer code is already the account's credential, and a second copy adds
  risk without adding authority.

## Consequences

- A keyholder who only presses board buttons still needs no credential. ADR
  0001 stands for lockee-side actions.
- `/template view` is private and never a share post. It may show the keyholder
  their own passcode, but a share post still never prints it.
- The existing rejected-code rule applies: an unauthorized ChastiSafe response
  drops the saved code and tells the member to `/login` again.
- Lockee-side history and status never gain keyholder-only fields.
