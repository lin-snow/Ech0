import type { CommentValidationError, CommentValidationErrors, CommentValidationField } from "@/entities/comment";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from "@ech0/ui/dialog";
import { Field, FieldLabel } from "@ech0/ui/field";
import { Textarea } from "@ech0/ui/textarea";
import { Loader2, X } from "lucide-react";
import { useEffect, useState, type SubmitEvent } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey, fieldErrorsOf, isApiError } from "@/api/errors";
import { useSession } from "@/api/session";
import {
  COMMENT_LIMITS,
  validateCommentContent,
  validateGuestComment,
} from "@/entities/comment";
import { useAuthMethods } from "@/features/auth/api";
import { CaptchaGate, useCaptcha } from "@/features/captcha";
import { toast } from "@/lib/toast";
import { FormAlert } from "@/components/ui/FormAlert";
import { TextField } from "@/components/ui/TextField";
import { commentFormQuery, useCreateComment } from "../api";

export interface ComposerTarget {
  parentId: string;
  rootId: string;
  authorName: string;
}

export interface CommentComposerDialogProps {
  echoId: string;
  target: ComposerTarget | null;
  onClearTarget: () => void;
  onClose: () => void;
  onSubmitted: (rootId?: string) => void;
}

const CONTENT_FIELD_MAX = COMMENT_LIMITS.content;
const NAME_FIELD_MAX = COMMENT_LIMITS.authorName;
const WEBSITE_FIELD_MAX = COMMENT_LIMITS.authorWebsite;

/**
 * One dialog serves both a new root comment and a reply. It is mounted only
 * while open, so the single-use form token and captcha always start fresh.
 */
export function CommentComposerDialog({
  echoId,
  target,
  onClearTarget,
  onClose,
  onSubmitted,
}: CommentComposerDialogProps) {
  const { t } = useTranslation();
  const sessionQuery = useSession();
  const isMember = Boolean(sessionQuery.data?.user);
  const methodsQuery = useAuthMethods();
  const formQuery = useQuery(commentFormQuery(echoId));
  const mutation = useCreateComment();
  const form = formQuery.data;

  const [authorName, setAuthorName] = useState("");
  const [authorEmail, setAuthorEmail] = useState("");
  const [authorWebsite, setAuthorWebsite] = useState("");
  const [content, setContent] = useState("");
  const [honeypot, setHoneypot] = useState("");
  const [errors, setErrors] = useState<CommentValidationErrors>({});
  const [formError, setFormError] = useState("");

  const captchaRequired = Boolean(form?.captchaEnabled);
  const captcha = useCaptcha(captchaRequired, methodsQuery.data?.captcha?.endpoint, "manual");

  const formReadyKey = form ? `${form.formToken}:${formQuery.dataUpdatedAt}` : "";
  const [readyFor, setReadyFor] = useState("");
  const ready = !form || form.minSubmitMs <= 0 || readyFor === formReadyKey;

  useEffect(() => {
    if (!form || form.minSubmitMs <= 0) return;
    const readyAt = formQuery.dataUpdatedAt + form.minSubmitMs;
    const timer = window.setTimeout(() => {
      setReadyFor(`${form.formToken}:${formQuery.dataUpdatedAt}`);
    }, Math.max(0, readyAt - Date.now()));
    return () => window.clearTimeout(timer);
  }, [form, formQuery.dataUpdatedAt]);

  const busy = mutation.isPending;
  const captchaSatisfied = !captchaRequired || captcha.phase === "solved";
  const showWaitHint = Boolean(form?.enabled) && !ready && !busy;

  const fieldErrorMessage = (
    error: CommentValidationError | undefined,
    field: CommentValidationField,
  ): string | undefined => {
    if (!error) return undefined;
    switch (error) {
      case "required":
        return t("comments.validation.required");
      case "tooLong":
        return t("comments.validation.tooLong", {
          max:
            field === "content"
              ? CONTENT_FIELD_MAX
              : field === "authorName"
                ? NAME_FIELD_MAX
                : WEBSITE_FIELD_MAX,
        });
      case "tooManyBytes":
        return t("comments.validation.tooManyBytes", { max: COMMENT_LIMITS.authorEmailBytes });
      case "invalidEmail":
        return t("comments.validation.invalidEmail");
      case "invalidWebsite":
        return t("comments.validation.invalidWebsite");
      case "controlCharacters":
        return t("comments.validation.controlCharacters");
    }
  };

  const clearFieldError = (field: CommentValidationField) => {
    setErrors((current) => {
      if (!current[field]) return current;
      return { ...current, [field]: undefined };
    });
  };

  const handleClose = () => {
    if (!busy) onClose();
  };

  const submit = async (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!form?.enabled || !ready || !captchaSatisfied || busy) return;

    const nextErrors: CommentValidationErrors = isMember
      ? (() => {
          const error = validateCommentContent(content);
          return error ? { content: error } : {};
        })()
      : validateGuestComment({ authorName, authorEmail, authorWebsite, content });

    setErrors(nextErrors);
    if (Object.values(nextErrors).some(Boolean)) return;

    setFormError("");
    try {
      await mutation.mutateAsync({
        echoId,
        parentId: target?.parentId,
        content: content.trim(),
        authorName: isMember ? undefined : authorName.trim(),
        authorEmail: isMember ? undefined : authorEmail.trim(),
        authorWebsite: isMember ? undefined : authorWebsite.trim() || undefined,
        formToken: form.formToken,
        honeypot: isMember ? undefined : honeypot || undefined,
        captchaToken: captchaRequired ? captcha.token || undefined : undefined,
      });

      if (!isMember && form.requireApproval) {
        toast.info(t("comments.toast.pendingTitle"), t("comments.toast.pendingDescription"));
      } else {
        toast.success(t("comments.toast.published"));
      }
      onSubmitted(target?.rootId);
      onClose();
    } catch (error) {
      const violations = fieldErrorsOf(error);
      captcha.reset();

      if (violations.some((violation) => violation.field === "form_token")) {
        setFormError(t("comments.errors.formExpired"));
        void formQuery.refetch();
        return;
      }
      if (violations.some((violation) => violation.field === "parent_id")) {
        setFormError(t("comments.errors.replyUnavailable"));
        void formQuery.refetch();
        return;
      }
      if (isApiError(error) && (error.status === 409 || error.reason === "CONFLICT")) {
        setFormError(t("comments.errors.duplicate"));
        return;
      }
      if (isApiError(error) && error.status === 429) {
        setFormError(t("comments.errors.rateLimited"));
        return;
      }
      if (captchaRequired && isApiError(error) && error.code === 9) {
        setFormError(t("comments.errors.captcha"));
        void formQuery.refetch();
        return;
      }
      setFormError(t(errorMessageKey(error)));
    }
  };

  const replyDescription = target
    ? t("comments.composer.replyDescription", { name: target.authorName })
    : t("comments.composer.description");

  let body: React.ReactNode;
  if (formQuery.isPending) {
    body = (
      <div className="mt-lg flex items-center gap-sm text-compact text-muted" role="status">
        <Loader2 size={16} className="animate-spin motion-reduce:animate-none" aria-hidden="true" />
        {t("comments.composer.loading")}
      </div>
    );
  } else if (formQuery.isError && !form) {
    body = (
      <div className="mt-lg space-y-sm">
        <FormAlert>{t(errorMessageKey(formQuery.error))}</FormAlert>
        <Button type="button" variant="outline" size="md" onClick={() => void formQuery.refetch()}>
          {t("common.retry")}
        </Button>
      </div>
    );
  } else if (!form?.enabled) {
    body = (
      <div className="mt-lg border border-line bg-soft p-md text-compact text-ink-2">
        {t("comments.closed")}
      </div>
    );
  } else {
    const contentLength = Array.from(content).length;
    const contentError = fieldErrorMessage(errors.content, "content");

    body = (
      <form className="mt-lg" noValidate onSubmit={submit}>
        {formQuery.isError ? (
          <div className="mb-md">
            <FormAlert>{t(errorMessageKey(formQuery.error))}</FormAlert>
          </div>
        ) : formError ? (
          <div className="mb-md">
            <FormAlert>{formError}</FormAlert>
          </div>
        ) : null}

        {target ? (
          <div className="mb-md flex items-center justify-between gap-sm border border-line bg-soft px-md py-sm">
            <p className="min-w-0 truncate text-meta text-ink-2">
              {t("comments.composer.replyingTo", { name: target.authorName })}
            </p>
            <button
              type="button"
              onClick={onClearTarget}
              disabled={busy}
              className="shrink-0 text-meta text-muted underline-offset-2 hover:text-ink hover:underline disabled:pointer-events-none disabled:opacity-45"
            >
              {t("comments.composer.replyAsTopLevel")}
            </button>
          </div>
        ) : null}

        {!isMember ? (
          <div className="space-y-md">
            <div className="grid gap-md sm:grid-cols-2">
              <TextField
                id="comment-author-name"
                label={t("comments.composer.nameLabel")}
                value={authorName}
                onChange={(event) => {
                  setAuthorName(event.target.value);
                  clearFieldError("authorName");
                }}
                error={fieldErrorMessage(errors.authorName, "authorName")}
                autoComplete="name"
                maxLength={COMMENT_LIMITS.authorName}
                disabled={busy}
                required
              />
              <TextField
                id="comment-author-email"
                type="email"
                label={t("comments.composer.emailLabel")}
                value={authorEmail}
                onChange={(event) => {
                  setAuthorEmail(event.target.value);
                  clearFieldError("authorEmail");
                }}
                error={fieldErrorMessage(errors.authorEmail, "authorEmail")}
                autoComplete="email"
                disabled={busy}
                required
              />
            </div>
            <TextField
              id="comment-author-website"
              type="url"
              label={t("comments.composer.websiteLabel")}
              description={t("comments.composer.websiteHint")}
              value={authorWebsite}
              onChange={(event) => {
                setAuthorWebsite(event.target.value);
                clearFieldError("authorWebsite");
              }}
              error={fieldErrorMessage(errors.authorWebsite, "authorWebsite")}
              autoComplete="url"
              disabled={busy}
            />
            <input
              type="text"
              name="website_url"
              value={honeypot}
              onChange={(event) => setHoneypot(event.target.value)}
              tabIndex={-1}
              autoComplete="off"
              aria-hidden="true"
              className="hidden"
            />
          </div>
        ) : null}

        <Field className="mt-lg" invalid={Boolean(errors.content)}>
          <FieldLabel htmlFor="comment-content">{t("comments.composer.contentLabel")}</FieldLabel>
          <Textarea
            id="comment-content"
            rows={5}
            value={content}
            onChange={(event) => {
              setContent(event.target.value);
              clearFieldError("content");
            }}
            placeholder={t("comments.composer.contentPlaceholder")}
            aria-invalid={Boolean(errors.content) || undefined}
            aria-describedby={contentError ? "comment-content-error" : undefined}
            disabled={busy}
            autoFocus
            required
          />
          <div className="flex items-start justify-between gap-sm">
            <div>
              {contentError ? (
                <p id="comment-content-error" className="text-xs leading-relaxed text-danger">
                  {contentError}
                </p>
              ) : null}
            </div>
            <span className="shrink-0 text-meta text-muted tabular-nums">
              {t("comments.composer.counter", {
                count: contentLength,
                max: COMMENT_LIMITS.content,
              })}
            </span>
          </div>
        </Field>

        {captchaRequired ? (
          <div className="mt-md">
            <CaptchaGate captcha={captcha} />
          </div>
        ) : null}

        <div className="mt-lg flex items-center justify-between gap-sm">
          <span className="min-w-0 text-meta text-muted" role="status">
            {showWaitHint ? t("comments.composer.preparing") : ""}
          </span>
          <div className="flex shrink-0 items-center gap-sm">
            <DialogClose
              render={
                <Button type="button" variant="outline" size="md" disabled={busy} />
              }
            >
              {t("common.cancel")}
            </DialogClose>
            <Button
              type="submit"
              variant="primary"
              size="md"
              disabled={!ready || !captchaSatisfied || busy}
            >
              {busy ? (
                <Loader2
                  size={14}
                  className="animate-spin motion-reduce:animate-none"
                  aria-hidden="true"
                />
              ) : null}
              {busy
                ? t("comments.composer.submitting")
                : target
                  ? t("comments.reply")
                  : t("comments.composer.submit")}
            </Button>
          </div>
        </div>
      </form>
    );
  }

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) handleClose();
      }}
    >
      <DialogContent className="max-h-[86dvh] max-w-[36rem] overflow-y-auto">
        <div className="flex items-start justify-between gap-sm">
          <div className="min-w-0">
            <DialogTitle>{target ? t("comments.reply") : t("comments.write")}</DialogTitle>
            <DialogDescription className="mt-2xs">{replyDescription}</DialogDescription>
          </div>
          <DialogClose
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("common.close")}
                disabled={busy}
                className="-mt-xs -mr-xs"
              />
            }
          >
            <X size={16} aria-hidden="true" />
          </DialogClose>
        </div>
        {body}
      </DialogContent>
    </Dialog>
  );
}
