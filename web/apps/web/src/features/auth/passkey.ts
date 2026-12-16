/**
 * WebAuthn transport helpers. The server speaks the standard JSON shape with
 * base64url strings; the browser API speaks bytes and BufferSource.
 */

export function base64urlToBytes(value: string): Uint8Array {
  const base64 = value.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64 + "=".repeat((4 - (base64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

export function bytesToBase64url(value: ArrayBuffer | Uint8Array): string {
  const bytes = value instanceof Uint8Array ? value : new Uint8Array(value);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

interface CredentialDescriptorJSON {
  id: string;
  type?: PublicKeyCredentialType;
  transports?: AuthenticatorTransport[];
}

interface RequestOptionsJSON {
  challenge: string;
  allowCredentials?: CredentialDescriptorJSON[];
  [key: string]: unknown;
}

interface CreationOptionsJSON {
  challenge: string;
  user: {
    id: string;
    name: string;
    displayName: string;
  };
  excludeCredentials?: CredentialDescriptorJSON[];
  [key: string]: unknown;
}

/** Turn the server's JSON request options into the browser's BufferSource form. */
export function normalizeRequestOptions(raw: unknown): PublicKeyCredentialRequestOptions {
  const { challenge, allowCredentials, ...rest } = publicKeyOptions(raw) as RequestOptionsJSON;
  if (typeof challenge !== "string" || challenge.length === 0) {
    throw new Error("passkey: missing challenge");
  }

  const allow = Array.isArray(allowCredentials)
    ? allowCredentials.map((credential) => ({
        ...credential,
        id: base64urlToBytes(credential.id) as BufferSource,
      }))
    : undefined;

  return {
    ...rest,
    challenge: base64urlToBytes(challenge) as BufferSource,
    ...(allow ? { allowCredentials: allow } : {}),
  } as PublicKeyCredentialRequestOptions;
}

/** Turn the server's registration options into the browser's BufferSource form. */
export function normalizeCreationOptions(raw: unknown): PublicKeyCredentialCreationOptions {
  const { challenge, user, excludeCredentials, ...rest } = publicKeyOptions(
    raw,
  ) as CreationOptionsJSON;
  if (typeof challenge !== "string" || challenge.length === 0) {
    throw new Error("passkey: missing challenge");
  }
  if (!user || typeof user.id !== "string" || user.id.length === 0) {
    throw new Error("passkey: missing user handle");
  }

  const exclude = Array.isArray(excludeCredentials)
    ? excludeCredentials.map((credential) => ({
        ...credential,
        id: base64urlToBytes(credential.id) as BufferSource,
      }))
    : undefined;

  return {
    ...rest,
    challenge: base64urlToBytes(challenge) as BufferSource,
    user: { ...user, id: base64urlToBytes(user.id) as BufferSource },
    ...(exclude ? { excludeCredentials: exclude } : {}),
  } as PublicKeyCredentialCreationOptions;
}

/** The JSON body `go-webauthn` expects for login finish. */
export function credentialToJSON(credential: PublicKeyCredential): Record<string, unknown> {
  const response: Record<string, unknown> = {
    clientDataJSON: bytesToBase64url(credential.response.clientDataJSON),
  };

  if ("authenticatorData" in credential.response) {
    const assertion = credential.response as AuthenticatorAssertionResponse;
    response.authenticatorData = bytesToBase64url(assertion.authenticatorData);
    response.signature = bytesToBase64url(assertion.signature);
    if (assertion.userHandle && assertion.userHandle.byteLength > 0) {
      response.userHandle = bytesToBase64url(assertion.userHandle);
    }
  }

  return {
    id: credential.id,
    rawId: bytesToBase64url(credential.rawId),
    type: credential.type,
    clientExtensionResults: credential.getClientExtensionResults?.() ?? {},
    response,
  };
}

/** The JSON body `go-webauthn` expects for registration finish. */
export function registrationCredentialToJSON(
  credential: PublicKeyCredential,
): Record<string, unknown> {
  const attestation = credential.response as AuthenticatorAttestationResponse;
  const transports = attestation.getTransports?.() ?? [];

  return {
    id: credential.id,
    rawId: bytesToBase64url(credential.rawId),
    type: credential.type,
    clientExtensionResults: credential.getClientExtensionResults?.() ?? {},
    response: {
      clientDataJSON: bytesToBase64url(attestation.clientDataJSON),
      attestationObject: bytesToBase64url(attestation.attestationObject),
      ...(transports.length > 0 ? { transports } : {}),
    },
  };
}

/**
 * `go-webauthn` serializes its options as `{"publicKey": {...}}`; the browser
 * calls take the inner object.
 */
function publicKeyOptions(raw: unknown): Record<string, unknown> {
  if (!raw || typeof raw !== "object") {
    throw new Error("passkey: invalid credential options");
  }
  const { publicKey } = raw as { publicKey?: unknown };
  if (!publicKey || typeof publicKey !== "object") {
    throw new Error("passkey: missing publicKey");
  }
  return publicKey as Record<string, unknown>;
}

export function passkeySupported(): boolean {
  return typeof window !== "undefined" && typeof window.PublicKeyCredential === "function";
}

let conditionalController: AbortController | null = null;

/**
 * Claim the browser's single conditional-mediation slot. A new request aborts
 * the previous one so a stale ceremony can never block an explicit sign-in.
 */
export function beginConditionalRequest(): AbortController {
  conditionalController?.abort();
  conditionalController = new AbortController();
  return conditionalController;
}

export function endConditionalRequest(controller: AbortController): void {
  if (conditionalController === controller) conditionalController = null;
}

/** Free the conditional slot before an explicit passkey sign-in. */
export function cancelConditionalRequest(): void {
  conditionalController?.abort();
  conditionalController = null;
}

/** Conditional UI is Chromium/Safari territory; older passkey support lacks it. */
export async function supportsConditionalMediation(): Promise<boolean> {
  if (!passkeySupported()) return false;
  const constructor = PublicKeyCredential as typeof PublicKeyCredential & {
    isConditionalMediationAvailable?: () => Promise<boolean>;
  };
  if (typeof constructor.isConditionalMediationAvailable !== "function") return false;
  try {
    return await constructor.isConditionalMediationAvailable();
  } catch {
    return false;
  }
}
