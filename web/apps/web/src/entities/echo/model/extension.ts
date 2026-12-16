import { z } from "zod";

/**
 * Echo extension payloads are opaque JSON on the wire and may come from a peer
 * instance. Parse them at the boundary; a renderer must never receive an
 * object that has not passed a schema.
 */
const extensionSchema = z.discriminatedUnion("type", [
  z.object({
    type: z.literal("music"),
    payload: z.object({ url: z.string().min(1) }),
  }),
  z.object({
    type: z.literal("video"),
    payload: z.object({ videoId: z.string().min(1) }),
  }),
  z.object({
    type: z.literal("github_project"),
    payload: z.object({ repoUrl: z.string().min(1) }),
  }),
  z.object({
    type: z.literal("website"),
    payload: z.object({ title: z.string(), site: z.string().min(1) }),
  }),
  z.object({
    type: z.literal("location"),
    payload: z.object({
      placeholder: z.string(),
      latitude: z.number(),
      longitude: z.number(),
    }),
  }),
  z.object({
    type: z.literal("tweet"),
    payload: z.object({
      url: z.string().min(1),
      username: z.string(),
      statusId: z.string(),
    }),
  }),
]);

export type EchoExtensionView = z.infer<typeof extensionSchema>;

export interface EchoExtensionInput {
  type?: string;
  schemaVersion?: number;
  payload?: unknown;
}

/**
 * Returns a ready-to-render extension, or `null` for an unknown type, an
 * unsupported schema version, or a payload that fails validation. `null` is the
 * only fallback: an Echo with a broken extension still renders its body.
 */
export function parseEchoExtension(
  input: EchoExtensionInput | null | undefined,
): EchoExtensionView | null {
  if (!input?.type) return null;

  const version = input.schemaVersion ?? 1;
  if (version !== 1) return null;

  const parsed = extensionSchema.safeParse({ type: input.type, payload: input.payload });
  return parsed.success ? parsed.data : null;
}
