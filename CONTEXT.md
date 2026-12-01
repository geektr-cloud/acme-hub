# Context

## Language

**consumer credential Secret**:
The Secret that holds an acme-hub consumer's endpoint and token, and is the trust unit for acme-hub requests.
_Avoid_: token Secret, consumer token

**managed TLS Secret**:
The Kubernetes Secret that holds the certificate and private key issued for an `ACMEHubCertificate`, and that the operator is allowed to overwrite and delete.
_Avoid_: target Secret, certificate Secret

**Auth Session**:
The signed, HttpOnly cookie that identifies the single `root` admin to `/api/*` after successful Passkey authentication. It carries only the opaque `passkey:root` identity, never a WebAuthn assertion, PGP signature or private key.
_Avoid_: auth cookie, login token, API token

**Passkey Credentials**:
The collection of WebAuthn credentials allowed to authenticate `root`. The legacy internal `passkey_credential` Setting remains valid, and each new credential uses an internal `passkey_credential:<id>` Setting. Every authentication reads this collection from D1, so additions and deletions apply across Worker isolates.
_Avoid_: single Passkey, admin password, user account, passkey private key

**Passkey Display Name**:
An optional, editable label that helps the administrator distinguish a **Passkey Credential**. It is neither an authentication identity nor part of PGP authorization.
_Avoid_: credential ID, authenticator model, Passkey username

**Passkey Registration Metadata**:
A display-only snapshot of a **Passkey Credential** at registration: AAGUID, attestation format, signature counter, transports, device type, BE (backup eligible, whether backup is permitted) and BS (backed up, whether it was backed up at registration). These values are descriptive rather than vendor-trusted proof or security-policy inputs.
_Avoid_: verified device metadata, authenticator identity, attestation policy

**PGP Bootstrap**:
The enrollment flow available anonymously only while no Passkey Credentials exist. A detached signature over the fixed `root` proof message, made by the private key trusted through `INITIAL_PUBLIC_KEY`, authorizes persisting a new credential; it does not create an Auth Session.
_Avoid_: PGP login, password reset, OpenPGP session

## acme-hub proxy

A proxy dedicated to acme-hub API traffic. It applies only to the client that
talks to acme-hub and is independent of the process or cluster's general egress
proxy, which may also carry Kubernetes API or unrelated traffic.

Not to be confused with:

- the cluster / process egress proxy (`HTTPS_PROXY`), which affects other
  clients as well
- the acme-hub endpoint itself
