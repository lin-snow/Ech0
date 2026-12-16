import { Button } from "@ech0/ui/button";
import { KeyRound, Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";

interface PasskeyButtonProps {
  pending: boolean;
  disabled?: boolean;
  onClick: () => void;
}

export function PasskeyButton({ pending, disabled, onClick }: PasskeyButtonProps) {
  const { t } = useTranslation();

  return (
    <Button
      type="button"
      variant="outline"
      size="md"
      className="w-full"
      disabled={disabled || pending}
      aria-busy={pending}
      onClick={onClick}
    >
      {pending ? (
        <Loader2 size={16} className="animate-spin motion-reduce:animate-none" aria-hidden="true" />
      ) : (
        <KeyRound size={16} aria-hidden="true" />
      )}
      {t(pending ? "auth.passkey.pending" : "auth.passkey.button")}
    </Button>
  );
}
