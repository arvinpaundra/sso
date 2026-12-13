# Glossary (ubiquitous language)

Code, database tables, docs and issues use these words. A new domain term is added here before it is used.

| Term | Meaning | Don't say | Context |
|---|---|---|---|
| **Account** | One person's identity on the platform | user | identity |
| **Identity** | A provider login (Google) linked to an Account | social account | identity |
| **Subject** | The public, stable `acc_…` ID that Clients see | user ID | identity |
| **SSO Session** | Being signed in at `sso.<domain>` | login, token | session |
| **Client** | A registered app | app, platform | client |
| **Connection** | The record that an Account has used a Client; unlinking the Client revokes it and the next sign-in to the Client restores it | connected app | client |
| **Client Session** | A Client's own session; the SSO does not store it | session | outside the SSO |
| **Authorization Code** | Single-use code a Client exchanges for tokens | auth token | grant |
| **Refresh Token Family** | All rotations of one refresh token; revoked together | session | grant |
| **Sign-in Failure** | One wrong password for an email; five within 15 minutes lock password sign-in for that email | failed login | identity |
| **Confirmation Link** | The emailed link that confirms an Account's email and signs the Person in; it works once, for 24 hours, until a newer one replaces it | verification token, magic link | identity |
| **Reset Link** | The emailed link that lets a Person choose a new password and signs them in; it works once, for 1 hour, until a newer one replaces it | reset token, recovery link | identity |
| **Auth Request** | A Client's pending `/authorize` request, kept until the Person signs in or it expires | login request | grant |
| **Reference code** | The short code on an error page that finds its log entry, e.g. `7F3K-92QD` | error ID | outside the contexts |
| **Sign-out** | Ends the SSO Session and notifies Clients | logout | session |
| **Sign-out Request** | A sign-out waiting for the Person's confirmation; it expires after 10 minutes | logout request | session |
| **Logout Delivery** | One back-channel logout notice owed to a Client after a Sign-out | logout event | session |
| **Deletion Notice** | One notice owed to a linked Client after an Account was deleted | deletion event | session |
| **Proof of sign-in** | The ID token a Client shows to act on the Account of the Person signed in to it | hint | grant |
| **Revoke** | Invalidates an SSO Session, Connection or Refresh Token Family | delete | all |

Names fixed by OpenID Connect (`/logout`, `sub`, `client_id`, "back-channel logout") stay as the specification writes them.
