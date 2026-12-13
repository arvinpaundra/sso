# 01 — Functional Requirements

Priority uses MoSCoW: **M**ust, **S**hould, **C**ould, **W**on't. Requirement IDs (`FR-x`) are referenced throughout the other docs. Written and changed only by the product role (`/feature`).

## Actors

- **Person**: anyone who uses one of our apps. They have at most one Account, and sign in to it with Google or with an email and password.
- **Client**: one of our own (first-party) apps, on a subdomain of the same domain. It sends people to `sso.<domain>` to sign in and to sign out, and is registered with a name and a logo.
- **Operator**: the team running the platform. They register Clients, and allow the ones that may delete an Account (FR-7); there is no screen for this yet.

---

## FR-1 Sign in once, use every app (M)

A Person who uses several of our apps needs one Account and one sign-in: they sign in once at `sso.<domain>`, with Google or with their email and password, and every other app then signs them in without asking again. Clients get a stable identity for that Person without handling sign-in themselves.

- When a Client sends a Person who isn't signed in, they see a sign-in page that names that Client, with an email and password form, then **Continue with Google** below it, a **Forgot password?** link (FR-4) and a **Create an account** link (FR-3).
- The first time a Google login completes, it creates the Person's Account. The same Google login always reaches the same Account afterwards, even if its email address has changed at Google. Each Google sign-in updates the Account's email and picture, and its name unless the Person changed it (FR-5).
- A Google login seen for the first time whose email already belongs to an Account that signs in with a password is refused: the Person is told to sign in with their password. Accounts are never joined by email.
- A Person can sign in with their email and password once that email is confirmed (FR-3).
- A wrong email or password gets one message, whether or not the email has an Account.
- After 5 wrong passwords for one email within 15 minutes, password sign-in for that email is refused for 15 minutes. Google sign-in and resetting the password still work.
- After signing in, the Person lands back on the Client they came from, signed in.
- While signed in at `sso.<domain>`, any other Client signs them in with no page and no click.
- A Client can check whether the Person is signed in without showing any page. If they aren't, the Client is told so and nothing is shown.
- Clients receive the Account's stable Subject (`acc_…`), the Person's name, email address and, when Google gave one, profile picture.
- A sign-in at `sso.<domain>` lasts at most 30 days, and ends after 7 days in which no Client signed the Person in.
- Opening `sso.<domain>` directly shows the sign-in page without a Client name, or, when signed in, which account is signed in with a **Sign out** button.
- Every page shows the brand of the Client that sent the Person: its registered name and logo. A page no Client sent shows no brand: no logo, and "every app" instead of an app's name.
- A request from an unregistered Client, or one asking to return the Person to an address the Client didn't register, shows an error page and never sends the Person anywhere.
- **Won't:** providers other than Google; a consent screen; a list of connected apps, or a screen to revoke one (an app can unlink itself, FR-6); changing email or password while signed in; a screen to register Clients; switching between several Accounts in one browser; two-factor sign-in.

**Screens** (layout and blocks: `docs/design/base.html`; copy word for word, `<…>` filled in)
- Every split-layout page (sign in, FR-3 create an account, FR-4 reset your password) has the dark art panel: the Client's logo and name at the top (none with no Client), "Single sign-on", "One account for every app.", "Sign in once, and every app knows it's you.", and at the bottom "Apps never see your password." On a phone the panel is hidden and the Client's logo sits above the form. Single-column pages show the Client's logo above the heading, or none with no Client.
- **Sign in** (split): "Welcome back" and "Sign in to continue to **<Client name>**." (opened directly: "Sign in once to use every app."); an Email field with placeholder "you@example.com"; a Password field with "Forgot password?" at the right of its label; **Sign in**; an "or" divider; **Continue with Google**; "New here? Create an account".
- Sign in, Google pressed: the Google button reads "Redirecting to Google…" with a spinner and is inactive.
- Sign in, password pressed: the button reads "Signing in…" with a spinner and is inactive.
- Sign in, field errors, shown under the field in red: "Enter your email address.", "Enter a valid email address.", "Enter your password."
- Sign in, wrong email or password: a red banner above the form, "That email and password don't match. Try again, or reset your password." ("reset your password" opens FR-4). The email stays filled in; the password is cleared.
- Sign in, locked: a red banner, "Too many attempts. Wait 15 minutes, or reset your password to sign in now."
- **Confirm your email first** (single column): "Confirm your email first" and "We sent a link to **<email>** when you created your account. Open it to finish, and you'll be signed in to <Client name>." (no Client: "…Open it to finish, and you'll be signed in."); **Send a new link** (secondary); "Back to sign in". After sending: a blue notice "We sent a new link. It can take a minute to arrive." and the button stays inactive for 60 seconds.
- **You're signed in** (single column): "You're signed in" and "Every app signs you in with this account automatically."; a profile card in one row: the avatar (the Google picture, or the name's initials), the name, the email, then two icon buttons, **Edit profile** (pencil, FR-5) and **Sign out**. They have no border or background until hovered or pressed; hovering or focusing one shows its label, and screen readers always read it. A long name or email is cut off with "…".
- You're signed in, **Sign out** pressed: a spinner replaces its icon, its label is "Signing out…", and both icon buttons are inactive.
- **Email already has an account** (single column): "This email already has an account" and "**<email>** already has an account that signs in with a password. Sign in with your email and password instead."; **Sign in with password**, which opens the sign-in page for the same Client with the email filled in; "Forgot password?", which opens FR-4.
- **Sign-in cancelled**: "Sign-in cancelled" and "You left Google before it finished. Nothing was changed."; **Try again**.
- **Google email not verified**: "We couldn't verify your email" and "The email on your Google account, **<email>**, isn't verified yet. Verify it with Google, or sign in with an email and password."; **Back to sign in**.
- **Invalid sign-in link**: "This sign-in link isn't valid" and "The app that sent you here isn't set up correctly. Go back to it and try again. If this keeps happening, contact that app's support."; "Reference: <code>"; no button.
- **Something went wrong**: "Something went wrong" and "We couldn't finish signing you in. Please try again in a minute."; **Try again**; "Reference: <code>".

**Acceptance**
- A Person who isn't signed in, sent by a Client, sees "Welcome back", "Sign in to continue to <Client name>", an Email and a Password field, **Sign in**, then **Continue with Google** below them, **Forgot password?** and **Create an account**.
- Completing Google sign-in with a Google login never seen before creates exactly one Account; the Client receives a Subject starting with `acc_`, and the Person's email address, name and picture.
- Signing in again with the same Google login, including after its email changed at Google, returns the same Subject and creates no Account.
- A first-time Google login whose verified email belongs to an Account with a password shows "This email already has an account", creates no Account and links nothing; **Sign in with password** shows the sign-in page with that email filled in.
- A sign-in page for a Client shows that Client's registered name and logo; opened directly, it shows no logo and "Sign in once to use every app."
- Signing in with the email and password of a confirmed Account returns the Person to the Client with that Account's Subject.
- A wrong password, an email with no Account, and the email of an Account with no password all show "That email and password don't match." The email stays filled in and the password field is empty.
- An empty email or password shows "Enter your email address." or "Enter your password." under that field; an invalid email shows "Enter a valid email address."
- The 6th sign-in attempt within 15 minutes, after 5 wrong passwords for that email, shows "Too many attempts." even with the right password; the same password works once 15 minutes have passed since the 5th wrong one.
- The right password for an Account whose email isn't confirmed shows "Confirm your email first"; **Send a new link** sends a new confirmation email, shows "We sent a new link.", and keeps the button inactive for 60 seconds.
- After signing in, the browser returns to the address the Client registered and sent, and the Client can exchange what it received for the Person's identity exactly once.
- While signed in, a second Client's sign-in returns the Person to that Client signed in, with no page shown.
- A Client checking silently gets the Person back signed in when there is a sign-in, and is told "not signed in" with no page shown when there isn't.
- Backing out at Google shows "Sign-in cancelled"; **Try again** shows the sign-in page for the same Client.
- A Google login whose email isn't verified shows "We couldn't verify your email" and creates no Account.
- An unregistered Client, or an unregistered return address, shows "This sign-in link isn't valid" with a reference code, and the browser is not redirected.
- 7 days after the last Client sign-in, or 30 days after signing in whatever the use, the next Client sign-in shows the sign-in page.
- Opening `sso.<domain>` while signed in shows "You're signed in" with the Account's name and email address.

## FR-2 Sign out everywhere (M)

A Person signing out of one of our apps expects to be signed out of all of them, so that the next person using the same browser can't use their apps.

- A Client can send the Person to sign out; the sign-in at `sso.<domain>` ends, and every Client the Person signed in to during that sign-in is told the Person signed out.
- When the Client says which Person is signing out, there is no page: the Person goes straight to the address the Client registered for after sign-out.
- When it doesn't, the Person confirms on a page that shows the Account first; **Cancel** keeps them signed in.
- When no registered address is given, the Person sees "You're signed out".
- Signing out in one browser leaves the Person's other browsers and devices signed in.
- When signing out fails, the Person is told so and can try again from the same page. Trying again never asks for a confirmation they already gave, and never signs out a Person who still has to confirm.
- **Won't:** signing out of a single Client only (each Client does that itself); signing out other devices; signing the Person out of Google.

**Screens** (single column)
- **Confirm sign-out**: "Sign out of every app?" and "You'll be signed out here and in every app you used in this browser."; the account card (avatar, name and email); **Sign out**; **Cancel** (secondary).
- Confirm, pressed: **Sign out** reads "Signing out…" with a spinner; both buttons are inactive.
- **Signed out**: "You're signed out" and "You've been signed out of every app in this browser."; **Sign in again** (secondary), which opens the sign-in page with no Client. Also shown when a sign-out link is opened while already signed out.
- **Page expired**: "This page has expired" and "For your security, sign-out pages expire after a while. You're still signed in."; **Sign out**, which shows a fresh confirmation.
- **Sign-out failed**: "Something went wrong" and "We couldn't finish signing you out. Please try again in a minute."; **Try again**; "Reference: <code>", left out when there is no code. Shown when **Sign out** fails on the confirmation or on "You're signed in" (no logo there), when the Account can't be loaded for the confirmation, and when a Client's sign-out request fails before any page is shown.
- Sign-out failed, **Try again** pressed after **Sign out** failed: the page stays, and the button reads "Signing out…" with a spinner and is inactive. If it fails again, the button is active again and the reference is the new one.
- Sign-out failed, **Try again** pressed in the other two cases: the confirmation is loaded again, or the Client's sign-out request is repeated as it was sent.

**Acceptance**
- A Client sending a signed-in Person to sign out, naming the Person, ends the sign-in with no page shown and returns the browser to the Client's registered post-sign-out address.
- A sign-out request that doesn't name the Person shows "Sign out of every app?" with the Account; **Sign out** ends the sign-in, **Cancel** shows "You're signed in".
- After sign-out, any Client's sign-in shows the sign-in page.
- Within 10 seconds of a sign-out, every Client the Person signed in to during that sign-in is notified of it for that Person's Subject; Clients they didn't use are not notified.
- A sign-out asking for an unregistered return address signs the Person out and shows "You're signed out", with no redirect.
- **Sign out** on the "You're signed in" page signs out with no confirmation and shows "You're signed out".
- Signing out in one browser leaves a sign-in in another browser working.
- A confirmation page submitted after it expired shows "This page has expired" and the Person stays signed in.
- A **Sign out** that fails, on the confirmation or on "You're signed in", shows "Something went wrong", **Try again** and the reference code.
- **Try again** after a failed **Sign out** signs out with no second confirmation, and the Person ends up where the first attempt would have taken them.
- While that runs, the button reads "Signing out…" and is inactive; a second failure shows **Try again** with the new reference code.
- **Try again** after the confirmation expired shows "This page has expired"; after the sign-in already ended, it shows "You're signed out".
- When the Account can't be loaded for the confirmation, **Try again** shows "Sign out of every app?" once it can, and the Person stays signed in until they press **Sign out**.
- A Client's sign-out request that fails before any page is shown shows "Something went wrong" with that Client's logo, **Try again** and the reference code, never raw error data. **Try again** then does what the request would have done: with the Person named, it signs them out and returns them to the Client's registered address; otherwise it shows "Sign out of every app?".

## FR-3 Create an account with email (M)

A Person without a Google account, or who would rather not use it, needs to create an Account with their name, email and a password, and prove the email is theirs.

- **Create an account** on the sign-in page opens a form with Name, Email and Password fields, then **Continue with Google** below it, for the same Client.
- A password has at least 8 characters.
- Creating the Account sends a confirmation link to the email; the Account can't sign in with its password until the link is opened.
- The link works once, for 24 hours. Opening it confirms the email, signs the Person in and takes them to the Client they started from.
- **Send a new link** sends a fresh link, at most once a minute; earlier links stop working.
- When the email already has an Account, the form says so and how to sign in, or, when that email isn't confirmed yet, offers a new link. Nothing is created or changed, the first name and password stay, and no email is sent unless the Person asks for the new link. This page therefore shows which emails have an Account; the sign-in and reset pages still don't.
- **Won't:** usernames; choosing a profile picture; checking passwords against breach lists; inviting others.

**Screens**
- **Create your account** (split): "Create your account" and "One account for every app. You'll continue to **<Client name>** when you're done."; a Name field with placeholder "Your name"; Email ("you@example.com"); Password with the hint "At least 8 characters."; **Create account**; an "or" divider; **Continue with Google**; "Already have an account? Sign in".
- Create, pressed: the button reads "Creating account…" with a spinner and is inactive.
- Create, field errors under the field in red: "Enter your name.", "Enter a valid email address.", "Use at least 8 characters."
- Create, email already has a confirmed Account with a password: a red banner above the form, "This email already has an account. Sign in, or reset your password." ("Sign in" opens the sign-in page for the same Client with the email filled in; "reset your password" opens FR-4). The name and email stay filled in; the password is cleared. The banner goes when **Create account** is pressed again.
- Create, email already has an Account that signs in only with Google: the same, with "This email already has an account. It signs in with Google, so use Continue with Google below." and no links.
- Create, email already has an Account that isn't confirmed yet: the same, with "You already started creating an account with this email. Open the link we sent you, or send a new link." ("send a new link" sends one and shows Check your email with the notice and the button inactive for 60 seconds).
- **Check your email** (single column): "Check your email" and "We sent a link to **<email>**. Open it within 24 hours to finish creating your account."; **Send a new link** (secondary); "Use a different email", which goes back to the form with the name filled in. After sending: the blue notice "We sent a new link. It can take a minute to arrive." and the button stays inactive for 60 seconds.
- **Link expired** (single column): "This link has expired" and "Confirmation links work once, for 24 hours. Send yourself a new one."; the Email field, filled in; **Send a new link**, which shows Check your email with the notice.
- Emails carry the brand of the Client the Person started from: its name as the sender and its logo at the top. With no Client, the sender is "Your account team", there is no logo, and "for <Client name>" is left out.
- Email **"Confirm your email for <Client name>"**: "Hi <name>, confirm this is your email to finish creating your account."; a **Confirm email** button; "This link works once, for 24 hours. If you didn't create an account, ignore this email and nothing happens."

**Acceptance**
- **Create an account** on the sign-in page for a Client shows "Create your account" naming that Client, Name, Email and Password, **Create account**, then **Continue with Google** below them.
- An empty name shows "Enter your name."; an invalid email "Enter a valid email address."; a password under 8 characters "Use at least 8 characters." The name and email stay filled in, the password field is empty, and no Account is created.
- Valid details create one Account with an unconfirmed email, send one email "Confirm your email for <Client name>", and show "Check your email" with that address.
- Signing in with that email and password before the link is opened shows "Confirm your email first".
- Opening the link within 24 hours confirms the email, signs the Person in and returns them to the Client they started from, with that Account's Subject.
- Opening the link a second time, after 24 hours, or after a newer link was sent shows "This link has expired".
- **Send a new link** sends a new email and shows "We sent a new link."; it is inactive for 60 seconds after each send.
- Creating an account with an email that already has a confirmed Account with a password shows "This email already has an account. Sign in, or reset your password." on the form, creates and changes nothing, and sends no email. The name and email stay filled in and the password field is empty.
- With an email whose Account signs in only with Google, the form shows "This email already has an account. It signs in with Google, so use Continue with Google below." instead; nothing is created or changed, and no email is sent.
- With an email whose Account isn't confirmed yet, the form shows "You already started creating an account with this email. Open the link we sent you, or send a new link." instead; nothing is created or changed, including the first name and password, and no email is sent.
- **send a new link** in that banner sends a new confirmation email, at most once a minute, and shows "Check your email" with "We sent a new link."; opening that link signs the Person in to the Account they first created.
- **Sign in** in the first banner shows the sign-in page for the same Client with the email filled in; **reset your password** shows "Reset your password".

## FR-4 Reset a forgotten password (M)

A Person who forgot their password needs to choose a new one using only their email, without anyone learning which emails have an Account.

- **Forgot password?** on the sign-in page asks for the email and sends a reset link to it when it has an Account.
- The page after sending looks the same whether or not the email has an Account.
- The link works once, for 1 hour; sending again, at most once a minute, makes earlier links stop working.
- Choosing a new password (at least 8 characters) saves it, confirms the email, ends the Person's sign-ins on every other browser and device, lifts a too-many-attempts lock, and signs them in here.
- An Account that signs in only with Google gets an email saying so instead of a reset link; no password is added. Accounts are never joined by email.
- **Won't:** changing the password while signed in; security questions; resetting by text message.

**Screens**
- **Reset your password** (split): "Reset your password" and "Enter your account's email. We'll send you a link to choose a new password."; the Email field, filled in from the sign-in page when typed there; **Send reset link**; "Back to sign in".
- Reset, pressed: the button reads "Sending…" with a spinner and is inactive. Error under the field: "Enter a valid email address."
- **Check your email** (single column): "Check your email" and "If **<email>** has an account, we sent it a link. It works once, for 1 hour."; **Send again** (secondary), inactive for 60 seconds after each send; "Back to sign in".
- **Choose a new password** (single column): "Choose a new password" and "For **<email>**."; a New password field with the hint "At least 8 characters."; **Save password**. Pressed: "Saving…" with a spinner. Error: "Use at least 8 characters."
- **Password changed**: "Password changed" and "You're signed in. We signed you out on every other browser and device."; **Continue to <Client name>**, or **Done** with no Client.
- **Link expired**: "This link has expired" and "Reset links work once, for 1 hour."; **Send a new link**, which opens Reset your password; "Back to sign in".
- Email **"Reset your password for <Client name>"** (branded as in FR-3): "Hi <name>, we got a request to reset the password for your account."; a **Choose a new password** button; "This link works once, for 1 hour. If you didn't ask for this, ignore this email: your password stays the same."
- Email **"Your account signs in with Google"** (branded as in FR-3): "Hi <name>, someone asked to reset the password for your account, but it signs in with Google and has no password."; a **Sign in** button; "If this wasn't you, ignore this email: nothing has changed."

**Acceptance**
- **Forgot password?** shows "Reset your password" with an Email field, filled in with what the Person typed on the sign-in page.
- An empty or invalid email shows "Enter a valid email address." and sends nothing.
- A valid email shows "Check your email" whether or not it has an Account; an Account with a password receives "Reset your password for <Client name>", an Account that signs in only with Google receives "Your account signs in with Google", and any other email receives nothing.
- **Send again** is inactive for 60 seconds after each send; each send makes earlier links stop working.
- Opening a valid link shows "Choose a new password" with the Account's email.
- A new password under 8 characters shows "Use at least 8 characters." and changes nothing.
- Saving a valid password shows "Password changed"; the old password no longer works, the new one does, and the Person's sign-ins in other browsers have ended.
- After a reset, **Continue to <Client name>** returns the Person to the Client they started from, signed in; with no Client it reads **Done** and shows "You're signed in".
- Opening the link a second time, after 1 hour, or after a newer link was sent shows "This link has expired".
- A reset lifts a too-many-attempts lock on that email at once.
- A reset request for an Account that signs in only with Google adds no password: signing in with any password for that email still shows "That email and password don't match."

## FR-5 Edit your profile (S)

A Person whose details are wrong or have changed needs to correct them once, at `sso.<domain>`, and have every app show the new ones. Today that means the name; other details may follow.

- **Edit profile** on "You're signed in" opens a page with the current name filled in, and the email shown but not editable.
- A Client can link to that page, but can't change the details itself. Someone who isn't signed in gets the sign-in page first, then "You're signed in".
- The name must not be blank and has at most 100 characters. Spaces around it are removed.
- Clients get the new name the next time they ask for the Person's details or sign them in.
- A name the Person changed stays: later Google sign-ins update the email and picture, but not the name. A name never changed still follows Google.
- **Cancel** changes nothing and returns to "You're signed in".
- **Won't:** changing the email, password or picture; new details such as a phone number; changing details from inside a Client; returning to the Client afterwards; going back to Google's name automatically; telling Clients immediately.

**Screens** (single column, no logo)
- **You're signed in**: the profile card with **Edit profile** and **Sign out**, described in FR-1.
- **Edit profile**: "Edit profile" and "Every app shows these details the next time it signs you in."; a card with a Name field (placeholder "Your name") and an inactive Email field with the hint "Your email can't be changed."; below them **Cancel** (no border) and **Save changes**, inactive until something changes.
- Edit profile, saving: the button reads "Saving…" with a spinner; the Name field and both buttons are inactive.
- Edit profile, errors under the Name field in red: "Enter your name.", "Use at most 100 characters."
- Edit profile, saving failed: a red banner at the top of the card, "We couldn't save your changes. Please try again in a minute.", with "Reference: <code>" on its own line inside it. The code never breaks across lines. The typed name stays and **Save changes** works again.
- Saved: "You're signed in" with the new name and a blue notice above the card, "Your profile was updated.", gone after a reload.

**Acceptance**
- **Edit profile** shows the current name and email; the email can't be edited, and **Save changes** is inactive while the name is unchanged.
- Saving a valid name shows "You're signed in" with the new name and "Your profile was updated."
- The Person's details and the next sign-in to any Client show the new name, with the same Subject.
- "  Rina Hartono  " is saved as "Rina Hartono".
- An empty name or only spaces shows "Enter your name."; 101 characters shows "Use at most 100 characters."; neither changes anything. 100 characters is accepted.
- **Cancel** shows "You're signed in" with the old name and no notice.
- After a changed name, signing in with Google keeps it and still updates the email and picture. Without a change, the name follows Google.
- A failed save shows "We couldn't save your changes." with a reference code, keeps the typed name and changes nothing.
- Opening the page or saving while signed out shows the sign-in page and changes nothing.
- Only the signed-in Person's Account changes.

## FR-6 Unlink an app from your account (S)

A Person who is done with one app needs to remove it from their Account without losing the Account or their other apps.

- A Client can unlink itself from the Account of the Person signed in to it. It can't unlink another Client.
- It is allowed only while the Person's sign-in at `sso.<domain>` is active. Otherwise the Client is told to have them sign in again.
- Unlinking is immediate: the Client can no longer read the Person's details with anything it was given before.
- The Account, the sign-in at `sso.<domain>` and all other Clients stay as they are.
- The Client erases its own data and ends its own sessions. It is sent no notice, because it made the request.
- Signing in to that Client again links it again, with the same Subject. The Client decides what the Person finds there.
- **Won't:** a list of linked apps; unlinking one Client from another or from `sso.<domain>`; blocking a Client from being linked again.

**Acceptance**
- After unlinking, the Client's earlier proof of sign-in is refused.
- The Person is still signed in at `sso.<domain>`, and other Clients still sign them in with no page shown.
- The Account's name, email, picture, password and Google login are unchanged.
- Signing in to the unlinked Client again works and returns the same Subject.
- A Client that has been unlinked and not linked again gets no later sign-out or deletion notice for that Person.
- A request with no valid proof of sign-in, or made after the Person signed out, is refused and changes nothing.

## FR-7 Delete your account everywhere (S)

A Person who no longer wants their Account needs to delete it from the app they are using, and have their personal data gone from the sign-in service and the deletion known to every app.

- A Client the Operator allowed can delete the Account of the Person signed in to it. Clients are not allowed unless the Operator says so.
- It is allowed only while the Person's sign-in at `sso.<domain>` is active, as in FR-6.
- The Client confirms with the Person first: it says what is lost and that this affects every app, and asks them to type their email. The deletion request itself asks for nothing more.
- Deletion is immediate and can't be undone. It happens completely or not at all, and never waits for a Client to answer.
- The name, email, picture, password and Google login are erased. What remains identifies nobody, and the Subject is never reused.
- The Person is signed out in every browser and device, every Client is unlinked, and emailed links stop working.
- Every Client still linked (FR-6), including the one that asked, is told straight away that the Account with that Subject was deleted. One that can't be reached is tried again for up to 24 hours.
- Signing in with the same Google login, or signing up with the same email, starts a new Account with a new Subject.
- **Won't:** a grace period or undo; a confirmation email; deleting a Client's own data (each Client does that when told); a screen at `sso.<domain>`; exporting data first.

**Acceptance**
- After a deletion, the next Client sign-in in every browser shows the sign-in page, and proof of sign-in issued earlier is refused.
- The stored Account holds no name, email, picture, password or Google login.
- The old email and password show "That email and password don't match.", and a reset request for that email sends nothing.
- Confirmation and reset links sent earlier show "This link has expired".
- The same Google login, or a new sign-up with the same email, gets a new Subject.
- Within 10 seconds, every Client still linked that registered for deletion notices is told, with the Person's Subject. Clients they never used, or that were unlinked, are not.
- With one Client unreachable, the Account is still deleted at once and the other Clients are told within 10 seconds; the unreachable one gets the notice if it is back within 24 hours.
- A deletion that fails part-way changes nothing: the Person stays signed in and no Client is told.
- A Client that isn't allowed is refused; the Account and all its sign-ins still work.
- A request with no valid proof of sign-in, or made after the Person signed out, is refused. Other Accounts are unchanged.

## FR-8 Look up the people who use an app (M)

An app that shows people to each other, such as the authors of shared decks, needs their current name and photo when those people aren't there to sign in. With this it can show them without keeping its own copies.

- A Client can ask for the details of several Accounts at once, by Subject, from its own server and with its own credentials. No Person needs to be signed in.
- It gets the Subject, the name and, when there is one, the profile picture of each Account, as they are at that moment. It never gets an email address, not even when asked for one.
- It gets only Accounts that have signed in to that Client and are still linked to it. Signing out doesn't change this. Unlinking the Client (FR-6) or deleting the Account (FR-7) ends it at once.
- Any other Subject is left out of the answer, and the rest are still returned. The answer never says why, so a Client can't learn whether an Account it doesn't know exists.
- One request takes 1 to 200 Subjects. A Subject sent twice is returned once.
- Every Client can do this for its own people; the Operator doesn't have to allow it.
- **Won't:** returning an email address; searching by name or email; listing everyone who uses a Client; any other details; changing anything; telling Clients when a detail changes; asking from a browser; choosing which details to receive.

**Acceptance**
- A Client asking for three Accounts that signed in to it gets the Subject, name and picture of all three, also after they signed out everywhere.
- No answer contains an email address, whatever the request asks for.
- An Account without a picture is returned, marked as having none.
- After a name is changed (FR-5), or a Google sign-in updates the picture, the next request returns the new value.
- An Account that only signed in to another Client, a deleted Account, an unlinked Account and a Subject that never existed are all left out in the same way. Valid ones in the same request are still returned.
- An unlinked Account is returned again after the Person signs in to that Client again.
- When no Subject matches, the answer is empty and not an error.
- 200 Subjects are accepted. 201, or none, is refused and returns no details.
- The same Subject sent twice is returned once.
- A missing or wrong credential, or an unregistered Client, is refused and returns no details. A signed-in Person's proof of sign-in isn't accepted instead.
- Asking changes nothing: it doesn't count as a Client sign-in and doesn't extend anyone's sign-in at `sso.<domain>`.
