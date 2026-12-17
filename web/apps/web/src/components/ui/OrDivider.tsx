/** The quiet "or" rule shared by the sign-in and step-up forms. */
export function OrDivider({ label }: { label: string }) {
  return (
    <div className="my-xs flex items-center gap-md text-xs text-muted">
      <span aria-hidden="true" className="h-px flex-1 bg-line" />
      <span>{label}</span>
      <span aria-hidden="true" className="h-px flex-1 bg-line" />
    </div>
  );
}
