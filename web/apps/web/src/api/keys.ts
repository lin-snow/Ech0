/**
 * Query key factories. Components never build key arrays by hand: a key is
 * owned by the module that owns the data, so invalidation stays scoped.
 *
 * Domain keys (echoes, users, settings) are added with their first slice; only
 * bootstrap keys exist until then.
 */
export const instanceKeys = {
  all: ["instance"] as const,
};

export const publicSettingsKeys = {
  all: ["public-settings"] as const,
};

export const sessionKeys = {
  all: ["session"] as const,
};
