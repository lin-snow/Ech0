import { Globe2, Lock, Users, type LucideIcon } from "lucide-react";
import type { EchoVisibility } from "../model/types";

export const ECHO_VISIBILITY = {
  public: {
    icon: Globe2,
    label: "echoCard.visibility.public",
    hint: "echoCard.visibility.publicHint",
  },
  protected: {
    icon: Users,
    label: "echoCard.visibility.protected",
    hint: "echoCard.visibility.protectedHint",
  },
  private: {
    icon: Lock,
    label: "echoCard.visibility.private",
    hint: "echoCard.visibility.privateHint",
  },
} as const satisfies Record<EchoVisibility, { icon: LucideIcon; label: string; hint: string }>;
