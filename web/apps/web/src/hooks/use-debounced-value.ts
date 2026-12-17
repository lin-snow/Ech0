import { useEffect, useState } from "react";

/**
 * Delay a rapidly changing value so dependent queries settle. The initial value
 * is returned unchanged, so a deep link searches without waiting.
 */
export function useDebouncedValue<T>(value: T, delay = 300): T {
  const [debounced, setDebounced] = useState(value);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delay);
    return () => window.clearTimeout(timer);
  }, [value, delay]);

  return debounced;
}
