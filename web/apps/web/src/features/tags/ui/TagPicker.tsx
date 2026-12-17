import { Popover, PopoverContent, PopoverTrigger } from "@ech0/ui/popover";
import { useQuery } from "@tanstack/react-query";
import { Check, Loader2, Plus, Search } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";
import type { TagRef } from "@/shared/ui/TagLink";
import { tagListQuery, useCreateTagMutation } from "../api";
import { normalizeTagName, TAG_LIMIT, TAG_NAME_MAX, type TagView } from "../model";

interface TagPickerProps {
  /** The caller's button; the popover wires its own open state onto it. */
  trigger: ReactElement;
  selected: readonly TagRef[];
  onToggle: (tag: TagRef) => void;
  /** The composer opens upward; the article header opens downward. */
  side?: "top" | "bottom";
  align?: "start" | "center" | "end";
}

/**
 * One tag picker for every writing surface. The popover stays open while you
 * add several tags, supports arrow-key selection, and keeps creation in the
 * same flow as choosing an existing tag.
 */
export function TagPicker({
  trigger,
  selected,
  onToggle,
  side = "top",
  align = "start",
}: TagPickerProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [activeIndex, setActiveIndex] = useState(-1);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const listId = useId();
  const { data: tags = [], isPending, isError, refetch } = useQuery(tagListQuery);
  const create = useCreateTagMutation();

  const selectedIds = new Set(selected.map((tag) => tag.id));
  const term = normalizeTagName(search);
  const needle = term.toLocaleLowerCase();
  const filtered = needle
    ? tags.filter((tag) => tag.label.toLocaleLowerCase().includes(needle))
    : tags;
  const exact = needle ? tags.find((tag) => tag.label.toLocaleLowerCase() === needle) : undefined;
  const canAdd = selected.length < TAG_LIMIT;
  const creatable =
    Boolean(term) && !exact && canAdd && !isPending && !isError && !create.isPending;
  const hasQuery = Boolean(search.trim());

  useEffect(() => {
    if (!open) return;
    const frame = requestAnimationFrame(() => inputRef.current?.focus());
    return () => cancelAnimationFrame(frame);
  }, [open]);

  useEffect(() => {
    if (!open || activeIndex < 0) return;
    const active = listRef.current?.querySelector<HTMLElement>('[data-active="true"]');
    active?.scrollIntoView?.({ block: "nearest" });
  }, [activeIndex, open]);

  const choose = (tag: TagView | TagRef) => {
    if (!selectedIds.has(tag.id) && !canAdd) {
      toast.info(t("tags.limit", { max: TAG_LIMIT }));
      return;
    }
    onToggle(tag);
    setSearch("");
    setActiveIndex(-1);
    inputRef.current?.focus();
  };

  const createTag = () => {
    if (!creatable) return;
    create.mutate(term, {
      onSuccess: (tag) => choose(tag),
      onError: (error) => toast.error(t("error.title"), t(errorMessageKey(error))),
    });
  };

  const onSearchKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (filtered.length === 0) return;
      const step = event.key === "ArrowDown" ? 1 : -1;
      setActiveIndex((current) => {
        if (current < 0) return step > 0 ? 0 : filtered.length - 1;
        return (current + step + filtered.length) % filtered.length;
      });
      return;
    }

    if (event.key !== "Enter") return;
    event.preventDefault();

    const active = activeIndex >= 0 ? filtered[activeIndex] : undefined;
    if (active) {
      choose(active);
      return;
    }
    if (exact) {
      choose(exact);
      return;
    }
    createTag();
  };

  const activeOption = activeIndex >= 0 ? filtered[activeIndex] : undefined;

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) {
          setSearch("");
          setActiveIndex(-1);
        }
      }}
    >
      <PopoverTrigger render={trigger} />

      <PopoverContent side={side} align={align} className="composer-popover composer-tag-popover">
        <div className="composer-tag-popover__head">
          <span className="composer-popover__title">{t("tags.title")}</span>
          <span className="composer-popover__meta">
            {t("tags.selected", { count: selected.length, max: TAG_LIMIT })}
          </span>
        </div>

        <label className="composer-search">
          <Search size={13} strokeWidth={1.8} aria-hidden="true" />
          <input
            ref={inputRef}
            value={search}
            onChange={(event) => {
              setSearch(event.target.value.slice(0, TAG_NAME_MAX));
              setActiveIndex(-1);
            }}
            onKeyDown={onSearchKeyDown}
            placeholder={t("tags.search")}
            aria-label={t("tags.search")}
            role="combobox"
            aria-haspopup="listbox"
            aria-expanded={open}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={activeOption ? `tag-option-${activeOption.id}` : undefined}
            maxLength={TAG_NAME_MAX}
            autoComplete="off"
            spellCheck={false}
          />
        </label>

        {isError ? (
          <div className="composer-tag-state">
            <p>{t("error.description")}</p>
            <button type="button" onClick={() => void refetch()}>
              {t("error.retry")}
            </button>
          </div>
        ) : (
          <div
            ref={listRef}
            id={listId}
            className="composer-tag-list x-scrollbar"
            role="listbox"
            aria-label={t("tags.title")}
            aria-multiselectable="true"
          >
            {isPending ? (
              <p className="composer-popover__note">{t("common.loading")}</p>
            ) : filtered.length === 0 ? (
              <p className="composer-popover__empty">
                {hasQuery ? t("tags.noMatch") : t("tags.none")}
              </p>
            ) : (
              filtered.map((tag, index) => {
                const isSelected = selectedIds.has(tag.id);
                return (
                  <button
                    key={tag.id}
                    id={`tag-option-${tag.id}`}
                    type="button"
                    role="option"
                    aria-selected={isSelected}
                    className="composer-tag-option"
                    data-selected={isSelected ? "true" : undefined}
                    data-active={index === activeIndex ? "true" : undefined}
                    onMouseEnter={() => setActiveIndex(index)}
                    onClick={() => choose(tag)}
                  >
                    <span className="composer-tag-option__label">#{tag.label}</span>
                    {isSelected ? (
                      <Check size={13} strokeWidth={2.2} aria-hidden="true" />
                    ) : (
                      <span className="composer-tag-option__count">{tag.usageCount}</span>
                    )}
                  </button>
                );
              })
            )}
          </div>
        )}

        {creatable ? (
          <button
            type="button"
            className="composer-tag-create"
            onClick={createTag}
            disabled={create.isPending}
          >
            {create.isPending ? (
              <Loader2 className="animate-spin" size={13} aria-hidden="true" />
            ) : (
              <Plus size={13} strokeWidth={2} aria-hidden="true" />
            )}
            {t("tags.create", { name: term })}
          </button>
        ) : null}

        {!canAdd ? (
          <p className="composer-popover__note">{t("tags.limit", { max: TAG_LIMIT })}</p>
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
