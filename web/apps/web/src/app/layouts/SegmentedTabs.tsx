export interface SegmentedTabOption<T extends string> {
  value: T;
  label: string;
}

interface SegmentedTabsProps<T extends string> {
  options: readonly SegmentedTabOption<T>[];
  value: T;
  onValueChange: (value: T) => void;
  /** Accessible name for the tab list. */
  label: string;
  /** When set, tabs receive stable ids and point at `<prefix>-panel-<value>`. */
  idPrefix?: string;
}

/**
 * In-page tab switching for a path that holds several configuration groups.
 * This is navigation within one form, not a route: the URL stays the same and
 * unsaved values survive a switch.
 */
export function SegmentedTabs<T extends string>({
  options,
  value,
  onValueChange,
  label,
  idPrefix,
}: SegmentedTabsProps<T>) {
  return (
    <div className="segmented" role="tablist" aria-label={label}>
      {options.map((option) => (
        <button
          key={option.value}
          id={idPrefix ? `${idPrefix}-tab-${option.value}` : undefined}
          type="button"
          role="tab"
          aria-selected={value === option.value}
          aria-controls={idPrefix ? `${idPrefix}-panel-${option.value}` : undefined}
          data-active={value === option.value || undefined}
          className="segmented__tab"
          onClick={() => onValueChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
