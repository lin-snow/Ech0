import type { EchoExtensionDraft } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { Field, FieldLabel } from "@ech0/ui/field";
import { Select } from "@ech0/ui/select";
import { ArrowLeft } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  buildExtension,
  draftOf,
  emptyExtension,
  EXTENSION_KINDS,
  type ExtensionDraft,
  type ExtensionError,
  type ExtensionKind,
} from "../model/extension";
import { TextField } from "@/components/ui/TextField";
import { ExtensionPreview } from "./ExtensionPreview";

interface ExtensionPanelProps {
  value: EchoExtensionDraft | null;
  onChange: (next: EchoExtensionDraft | null) => void;
  onBack: () => void;
}

const KIND_KEYS = {
  website: "composer.extension.kinds.website",
  music: "composer.extension.kinds.music",
  video: "composer.extension.kinds.video",
  github_project: "composer.extension.kinds.github_project",
  tweet: "composer.extension.kinds.tweet",
  location: "composer.extension.kinds.location",
} as const satisfies Record<ExtensionKind, string>;

const LABEL_KEYS = {
  website: "composer.extension.labels.website",
  music: "composer.extension.labels.music",
  video: "composer.extension.labels.video",
  github_project: "composer.extension.labels.github_project",
  tweet: "composer.extension.labels.tweet",
  location: "composer.extension.labels.location",
} as const satisfies Record<ExtensionKind, string>;

const HINT_KEYS = {
  website: "composer.extension.hints.website",
  music: "composer.extension.hints.music",
  video: "composer.extension.hints.video",
  github_project: "composer.extension.hints.github_project",
  tweet: "composer.extension.hints.tweet",
  location: "composer.extension.hints.location",
} as const satisfies Record<ExtensionKind, string>;

const ERROR_KEYS = {
  "music.url": "composer.extension.errors.music",
  "video.url": "composer.extension.errors.video",
  "github.url": "composer.extension.errors.github",
  "website.site": "composer.extension.errors.website",
  "location.label": "composer.extension.errors.label",
  "location.coordinates": "composer.extension.errors.coordinates",
  "tweet.url": "composer.extension.errors.tweet",
} as const satisfies Record<ExtensionError, string>;

/** Nothing typed yet: leaving now drops the extension instead of rejecting it. */
function isBlank(draft: ExtensionDraft): boolean {
  return (
    draft.url.trim() === "" &&
    draft.site.trim() === "" &&
    draft.title.trim() === "" &&
    draft.label.trim() === "" &&
    draft.latitude.trim() === "" &&
    draft.longitude.trim() === ""
  );
}

/**
 * The rich-card editor. It owns a text draft and only commits a payload the
 * feed can render, so a half-typed link never reaches the Echo.
 */
export function ExtensionPanel({ value, onChange, onBack }: ExtensionPanelProps) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<ExtensionDraft>(() => draftOf(value));
  const [error, setError] = useState<ExtensionError | null>(null);
  const extension = buildExtension(draft).extension;

  const patch = (values: Partial<ExtensionDraft>) => {
    setDraft((current) => ({ ...current, ...values }));
    setError(null);
  };

  const back = () => {
    if (isBlank(draft)) {
      onChange(null);
      onBack();
      return;
    }
    const result = buildExtension(draft);
    if (!result.extension) {
      setError(result.error);
      return;
    }
    onChange(result.extension);
    onBack();
  };

  return (
    <div className="flex flex-col gap-md" role="group" aria-label={t("composer.actions.extension")}>
      <header className="flex items-center justify-between">
        <Button type="button" size="sm" variant="ghost" onClick={back}>
          <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
          {t("composer.back")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          onClick={() => {
            setDraft(emptyExtension(draft.kind));
            setError(null);
            onChange(null);
          }}
        >
          {t("composer.clear")}
        </Button>
      </header>

      <Field>
        <FieldLabel htmlFor="composer-extension-kind">{t("composer.extension.kind")}</FieldLabel>
        <Select
          id="composer-extension-kind"
          value={draft.kind}
          options={EXTENSION_KINDS.map((kind) => ({ value: kind, label: t(KIND_KEYS[kind]) }))}
          onValueChange={(next) => {
            setDraft(emptyExtension(next as ExtensionKind));
            setError(null);
          }}
        />
      </Field>

      <ExtensionFields draft={draft} onPatch={patch} />

      {error ? (
        <p role="alert" className="text-xs text-danger">
          {t(ERROR_KEYS[error])}
        </p>
      ) : null}

      <div className="flex flex-col gap-xs">
        <span className="text-micro text-muted">{t("composer.extension.preview")}</span>
        <ExtensionPreview extension={extension} />
      </div>
    </div>
  );
}

function ExtensionFields({
  draft,
  onPatch,
}: {
  draft: ExtensionDraft;
  onPatch: (values: Partial<ExtensionDraft>) => void;
}) {
  const { t } = useTranslation();
  const hint = t(HINT_KEYS[draft.kind]);

  switch (draft.kind) {
    case "website":
      return (
        <>
          <TextField
            id="composer-extension-site"
            label={t("composer.extension.site")}
            description={hint}
            value={draft.site}
            placeholder="example.com"
            onChange={(event) => onPatch({ site: event.target.value })}
          />
          <TextField
            id="composer-extension-title"
            label={t("composer.extension.titleField")}
            value={draft.title}
            onChange={(event) => onPatch({ title: event.target.value })}
          />
        </>
      );

    case "location":
      return (
        <>
          <TextField
            id="composer-extension-place"
            label={t("composer.extension.place")}
            description={hint}
            value={draft.label}
            onChange={(event) => onPatch({ label: event.target.value })}
          />
          <div className="grid grid-cols-2 gap-sm">
            <TextField
              id="composer-extension-latitude"
              label={t("composer.extension.latitude")}
              value={draft.latitude}
              inputMode="decimal"
              onChange={(event) => onPatch({ latitude: event.target.value })}
            />
            <TextField
              id="composer-extension-longitude"
              label={t("composer.extension.longitude")}
              value={draft.longitude}
              inputMode="decimal"
              onChange={(event) => onPatch({ longitude: event.target.value })}
            />
          </div>
        </>
      );

    default:
      return (
        <TextField
          id="composer-extension-url"
          label={t(LABEL_KEYS[draft.kind])}
          description={hint}
          value={draft.url}
          onChange={(event) => onPatch({ url: event.target.value })}
        />
      );
  }
}


