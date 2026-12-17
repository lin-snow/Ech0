import { createApiClient } from "@ech0/api-client";

/**
 * The application's one API client, carried over from the Vue app unchanged.
 * The browser session travels in the `ech0_session` HttpOnly cookie, so there
 * is no token to store or attach here.
 */
export const api = createApiClient();
