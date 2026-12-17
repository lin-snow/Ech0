import { BirdLoader } from "./BirdLoader";

/** The router's default pending state: the echo bird, quiet and centered. */
export function RoutePending() {
  return <BirdLoader />;
}
