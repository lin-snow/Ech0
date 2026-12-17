import { cn } from "@ech0/ui/cn";
import { Popover, PopoverContent, PopoverTrigger } from "@ech0/ui/popover";
import { useQuery } from "@tanstack/react-query";
import { Heart, MessageCircle, SmilePlus } from "lucide-react";
import type { TFunction } from "i18next";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type PointerEvent,
} from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";
import { useLikeMutation, useReactionMutation } from "../api/mutations";
import { reactionCatalogQuery } from "../api/queries";
import type { EchoReaction, EchoView } from "../model/types";
import { EchoDetailLink } from "./EchoDetailLink";

export interface EchoActionsProps {
  echo: EchoView;
  /**
   * The thread link. Off on the detail surface, which already is the thread.
   */
  commentsAsLink?: boolean;
  className?: string;
}

/**
 * The row of things a reader can do to an Echo: like, react, and open its
 * thread. Counts stay visible only once someone used them; a zero is noise on
 * a quiet timeline.
 */
export function EchoActions({ echo, commentsAsLink = true, className }: EchoActionsProps) {
  const { t, i18n } = useTranslation();
  const locale = i18n.language;
  const [likePulse, setLikePulse] = useState(0);
  const like = useLikeMutation({
    onError: (error) => reportFailure(t, error),
  });
  const react = useReactionMutation({
    onError: (error) => reportFailure(t, error),
  });

  return (
    <div className={cn("echo-actions", className)}>
      <button
        type="button"
        className="echo-action echo-action--like"
        aria-pressed={echo.likes.liked}
        aria-label={echo.likes.liked ? t("echoCard.like.unlike") : t("echoCard.like.like")}
        onClick={() => {
          setLikePulse((pulse) => pulse + 1);
          like.mutate({ echoId: echo.id, liked: echo.likes.liked });
        }}
      >
        <span
          key={likePulse}
          className={cn(
            "echo-action__icon echo-like__icon",
            likePulse > 0 && "echo-like__icon--pop",
          )}
          aria-hidden="true"
        >
          <Heart className="echo-like__outline" size={17} strokeWidth={2} />
          <Heart className="echo-like__filled" size={17} strokeWidth={2} />
        </span>
        <RollingCount value={echo.likes.count} locale={locale} />
      </button>

      {echo.reactions
        .filter((reaction) => reaction.count > 0)
        .map((reaction) => (
          <ReactionChip
            key={reaction.key}
            reaction={reaction}
            onToggle={() =>
              react.mutate({
                echoId: echo.id,
                key: reaction.key,
                emoji: reaction.emoji,
                wasReacted: reaction.reacted,
              })
            }
          />
        ))}

      <AddReaction
        onReact={(key, emoji, wasReacted) =>
          react.mutate({ echoId: echo.id, key, emoji, wasReacted })
        }
      />

      {commentsAsLink ? (
        <EchoDetailLink
          echo={echo}
          hash="comments"
          label={t("echoCard.comments")}
          className="echo-action echo-action--playful echo-action--comment"
        >
          <MessageCircle size={17} aria-hidden="true" />
          <RollingCount value={echo.commentCount} locale={locale} />
        </EchoDetailLink>
      ) : (
        <span
          className="echo-action echo-action--static echo-action--comment"
          title={t("echoCard.comments")}
        >
          <MessageCircle size={17} aria-hidden="true" />
          <RollingCount value={echo.commentCount} locale={locale} />
          <span className="sr-only">{t("echoCard.comments")}</span>
        </span>
      )}
    </div>
  );
}

interface RollingCountProps {
  value: number;
  locale: string;
}

type CountDirection = "up" | "down";

interface CountState {
  current: string;
  currentValue: number;
  previous: string | null;
  direction: CountDirection;
  sequence: number;
}

interface CountSlot {
  key: string;
  place: number;
  previous: string | null;
  current: string | null;
}

function countSlots(previous: string, current: string): CountSlot[] {
  const previousChars = Array.from(previous);
  const currentChars = Array.from(current);
  const length = Math.max(previousChars.length, currentChars.length);
  const slots: CountSlot[] = [];

  for (let place = 0; place < length; place += 1) {
    slots.push({
      key: `place-${place}`,
      place,
      previous: previousChars[previousChars.length - 1 - place] ?? null,
      current: currentChars[currentChars.length - 1 - place] ?? null,
    });
  }

  return slots.reverse();
}

/**
 * A count that rolls digit by digit when its value changes. The first render
 * is static; only later changes animate, and the width follows the new value.
 */
function RollingCount({ value, locale }: RollingCountProps) {
  const formatted = value > 0 ? value.toLocaleString(locale) : "";
  const [state, setState] = useState<CountState>(() => ({
    current: formatted,
    currentValue: value,
    previous: null,
    direction: "up",
    sequence: 0,
  }));

  if (state.current !== formatted) {
    setState({
      current: formatted,
      currentValue: value,
      previous: state.current,
      direction: value >= state.currentValue ? "up" : "down",
      sequence: state.sequence + 1,
    });
  }

  const { current, previous, sequence, direction } = state;
  const rolling = previous !== null;
  const countRef = useRef<HTMLSpanElement>(null);
  const lastWidthRef = useRef(0);

  useEffect(() => {
    if (previous === null) return;
    const widest = Math.max(Array.from(previous).length, Array.from(current).length);
    const lastDelay = Math.min(Math.max(widest - 1, 0), 4) * 24;
    const timer = window.setTimeout(
      () => {
        setState((prevState) =>
          prevState.sequence === sequence ? { ...prevState, previous: null } : prevState,
        );
      },
      260 + lastDelay + 24,
    );
    return () => window.clearTimeout(timer);
  }, [current, previous, sequence]);

  useLayoutEffect(() => {
    const element = countRef.current;
    if (!element) return;
    const width = element.getBoundingClientRect().width;
    const previousWidth = lastWidthRef.current;
    lastWidthRef.current = width;
    if (previous === null || previousWidth === width) return;
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

    const animation = element.animate(
      [{ width: `${previousWidth}px` }, { width: `${width}px` }],
      { duration: 260, easing: "cubic-bezier(0.32, 0.72, 0, 1)" },
    );
    return () => animation.cancel();
  }, [previous, sequence]);

  const slots = countSlots(rolling ? (previous ?? "") : current, current);
  const empty = current === "" && !rolling;

  return (
    <span
      ref={countRef}
      className={cn(
        "echo-count",
        empty && "echo-count--empty",
        rolling && direction === "down" && "echo-count--down",
      )}
      aria-hidden="true"
    >
      <span className="echo-count__sizer">{current}</span>
      <span className="echo-count__digits">
        {slots.map((slot) => {
          const changed = rolling && slot.previous !== slot.current;
          return (
            <span
              key={slot.key}
              className="echo-count__slot"
              style={{ "--echo-count-delay": `${Math.min(slot.place, 4) * 24}ms` } as CSSProperties}
            >
              {changed && slot.previous !== null ? (
                <span
                  key={`out-${sequence}`}
                  className="echo-count__char echo-count__char--out"
                >
                  {slot.previous}
                </span>
              ) : null}
              {slot.current !== null ? (
                <span
                  key={changed ? `in-${sequence}` : "static"}
                  className={cn("echo-count__char", changed && "echo-count__char--in")}
                >
                  {slot.current}
                </span>
              ) : null}
            </span>
          );
        })}
      </span>
    </span>
  );
}

interface ReactionChipProps {
  reaction: EchoReaction;
  onToggle: () => void;
}

function ReactionChip({ reaction, onToggle }: ReactionChipProps) {
  const { t, i18n } = useTranslation();
  const label = reactionLabel(t, reaction.key) ?? reaction.emoji;

  return (
    <button
      type="button"
      aria-pressed={reaction.reacted}
      aria-label={`${label} ${reaction.count}`}
      title={label}
      onClick={onToggle}
      className="echo-action echo-action--playful echo-action--reaction"
    >
      <span aria-hidden="true" className="echo-action__emoji">
        {reaction.emoji}
      </span>
      <RollingCount value={reaction.count} locale={i18n.language} />
    </button>
  );
}

function AddReaction({
  onReact,
}: {
  onReact: (key: string, emoji: string, wasReacted: boolean) => void;
}) {
  const { t } = useTranslation();
  const { data = [] } = useQuery(reactionCatalogQuery);
  const [open, setOpen] = useState(false);
  const openTimer = useRef<number | null>(null);
  const closeTimer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (openTimer.current !== null) window.clearTimeout(openTimer.current);
      if (closeTimer.current !== null) window.clearTimeout(closeTimer.current);
    },
    [],
  );

  if (data.length === 0) return null;

  const clearOpenTimer = () => {
    if (openTimer.current === null) return;
    window.clearTimeout(openTimer.current);
    openTimer.current = null;
  };

  const cancelClose = () => {
    if (closeTimer.current === null) return;
    window.clearTimeout(closeTimer.current);
    closeTimer.current = null;
  };

  const clearTimers = () => {
    clearOpenTimer();
    cancelClose();
  };

  // Bonjour opens the reaction bar on hover after a short intent delay. Touch
  // and keyboard keep the normal click/focus path.
  const openOnHover = (event: PointerEvent<HTMLDivElement>) => {
    if (event.pointerType !== "mouse") return;
    cancelClose();
    if (open || openTimer.current !== null) return;
    openTimer.current = window.setTimeout(() => {
      openTimer.current = null;
      setOpen(true);
    }, 110);
  };

  const closeOnLeave = (event: PointerEvent<HTMLDivElement>) => {
    if (event.pointerType !== "mouse") return;
    clearOpenTimer();
    if (closeTimer.current !== null) return;
    closeTimer.current = window.setTimeout(() => {
      closeTimer.current = null;
      setOpen(false);
    }, 150);
  };

  return (
    <div className="echo-reaction-add" onPointerEnter={openOnHover} onPointerLeave={closeOnLeave}>
      <Popover
        open={open}
        onOpenChange={(next) => {
          clearTimers();
          setOpen(next);
        }}
      >
        <PopoverTrigger
          render={
            <button
              type="button"
              className="echo-action echo-action--playful echo-action--add"
              aria-label={t("echoCard.reaction.add")}
              title={t("echoCard.reaction.add")}
            />
          }
        >
          <SmilePlus size={17} aria-hidden="true" />
        </PopoverTrigger>
        <PopoverContent
          side="top"
          align="start"
          sideOffset={8}
          className="echo-reaction-menu"
          onPointerEnter={cancelClose}
          onPointerLeave={closeOnLeave}
        >
          <div className="echo-reaction-menu__grid">
            {data.map((item, index) => {
              const key = item.reaction ?? item.emoji ?? "";
              const emoji = item.emoji ?? "";
              if (!key || !emoji) return null;
              const label = reactionLabel(t, key) ?? emoji;

              return (
                <button
                  key={`${key}-${index}`}
                  type="button"
                  aria-label={label}
                  title={label}
                  onClick={() => {
                    onReact(key, emoji, false);
                    clearTimers();
                    setOpen(false);
                  }}
                  className="echo-reaction-option"
                  style={{ "--echo-reaction-delay": `${index * 24}ms` } as CSSProperties}
                >
                  <span aria-hidden="true">{emoji}</span>
                </button>
              );
            })}
          </div>
        </PopoverContent>
      </Popover>
    </div>
  );
}

function reactionLabel(t: TFunction, key: string): string | undefined {
  const labels: Record<string, string> = {
    haha: t("echoCard.reaction.haha"),
    wow: t("echoCard.reaction.wow"),
    sad: t("echoCard.reaction.sad"),
    cry: t("echoCard.reaction.cry"),
    party: t("echoCard.reaction.party"),
    full_moon: t("echoCard.reaction.full_moon"),
    new_moon: t("echoCard.reaction.new_moon"),
    fire: t("echoCard.reaction.fire"),
    mind_blown: t("echoCard.reaction.mind_blown"),
    melon: t("echoCard.reaction.melon"),
    dead: t("echoCard.reaction.dead"),
    think: t("echoCard.reaction.think"),
    eyes: t("echoCard.reaction.eyes"),
    clown: t("echoCard.reaction.clown"),
  };

  return labels[key];
}

function reportFailure(t: TFunction, error: unknown) {
  toast.error(t("error.title"), t(errorMessageKey(error)));
}
