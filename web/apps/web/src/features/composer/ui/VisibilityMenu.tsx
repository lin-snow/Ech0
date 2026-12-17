import { Menu, MenuContent, MenuRadioGroup, MenuRadioItem, MenuTrigger } from "@ech0/ui/menu";
import { Globe2, Lock, Users, type LucideIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { Visibility } from "@ech0/api-client";
import { ComposerAction } from "./ComposerAction";

interface VisibilityMenuProps {
  value: Visibility;
  onChange: (next: Visibility) => void;
}

const OPTIONS = [
  { value: "public", icon: Globe2, label: "composer.visibility.public" },
  { value: "protected", icon: Users, label: "composer.visibility.protected" },
  { value: "private", icon: Lock, label: "composer.visibility.private" },
] as const satisfies readonly { value: Visibility; icon: LucideIcon; label: string }[];

/** The footer action that chooses who may read the Echo. */
export function VisibilityMenu({ value, onChange }: VisibilityMenuProps) {
  const { t } = useTranslation();
  const active = OPTIONS.find((option) => option.value === value) ?? OPTIONS[0];
  const ActiveIcon = active.icon;

  return (
    <Menu>
      <MenuTrigger render={<ComposerAction label={t("composer.actions.visibility")} />}>
        <ActiveIcon strokeWidth={1.75} aria-hidden="true" />
      </MenuTrigger>

      <MenuContent side="top" align="end" className="w-48">
        <MenuRadioGroup value={value} onValueChange={(next) => onChange(next as Visibility)}>
          {OPTIONS.map(({ value: option, icon: OptionIcon, label }) => (
            <MenuRadioItem
              key={option}
              value={option}
              className="flex cursor-default items-center gap-sm rounded-control px-sm py-xs text-sm outline-hidden select-none data-[highlighted]:bg-soft data-[checked]:font-medium"
            >
              <OptionIcon size={15} strokeWidth={1.75} aria-hidden="true" />
              {t(label)}
            </MenuRadioItem>
          ))}
        </MenuRadioGroup>
      </MenuContent>
    </Menu>
  );
}
