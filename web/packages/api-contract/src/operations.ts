import type { components, paths } from "./generated/schema";

export type Paths = paths;
export type Path = keyof Paths;
export type HttpMethod = "get" | "post" | "put" | "patch" | "delete" | "head" | "options";
export type Method<P extends Path> = Extract<keyof Paths[P], HttpMethod>;
export type Operation<P extends Path, M extends Method<P>> = NonNullable<Paths[P][M]>;

export type RequestBody<P extends Path, M extends Method<P>> =
  Operation<P, M> extends {
    requestBody?: { content: { "application/json": infer Body } };
  }
    ? Body
    : never;

export type ResponseBody<P extends Path, M extends Method<P>> =
  Operation<P, M> extends { responses: infer Responses }
    ? {
        [Status in keyof Responses]: Responses[Status] extends {
          content: { "application/json": infer Body };
        }
          ? Body
          : never;
      }[keyof Responses]
    : never;

type SuccessStatus<K> = K extends 200 | 201 | 202 | 203 | 204 | 205 | 206 | 207 | 208 | 226
  ? true
  : K extends `2${string}`
    ? true
    : false;

type JsonBodyOf<R> = R extends { content: { "application/json": infer Body } } ? Body : never;

/** The JSON body of a 2xx response: the shape a caller can actually receive. */
export type SuccessBody<P extends Path, M extends Method<P>> =
  Operation<P, M> extends {
    responses: infer Responses;
  }
    ? {
        [K in keyof Responses]: SuccessStatus<K> extends true ? JsonBodyOf<Responses[K]> : never;
      }[keyof Responses]
    : never;

export type Schema<Name extends keyof components["schemas"]> = components["schemas"][Name];

/** Gateway responses emit every default value, so requiredness follows the schema. */
export type Present<T> = { -readonly [K in keyof T]-?: Exclude<T[K], undefined> };

/** `Present` applied to nested objects and arrays as well. */
export type Complete<T> = T extends readonly (infer U)[]
  ? Complete<U>[]
  : T extends object
    ? { -readonly [K in keyof T]-?: Complete<Exclude<T[K], undefined>> }
    : T;
