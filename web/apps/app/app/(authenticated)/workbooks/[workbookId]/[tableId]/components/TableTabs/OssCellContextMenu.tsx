'use client';

import { useEffect, useRef } from 'react';

export interface OssContextMenuItem {
  name: string;
  action: () => void;
}

export interface OssCellContextMenuProps {
  x: number;
  y: number;
  items: OssContextMenuItem[];
  onClose: () => void;
}

const MENU_MIN_WIDTH = 180;
const ITEM_HEIGHT_PX = 32;
const VIEWPORT_PADDING = 8;

export function OssCellContextMenu({
  x,
  y,
  items,
  onClose,
}: OssCellContextMenuProps) {
  const menuRef = useRef<HTMLDivElement>(null);
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    itemRefs.current[0]?.focus();
  }, [items.length]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
        return;
      }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        if (items.length === 0) return;
        e.preventDefault();
        const activeIdx = itemRefs.current.findIndex(
          (el) => el === document.activeElement
        );
        const delta = e.key === 'ArrowDown' ? 1 : -1;
        const nextIdx =
          activeIdx === -1
            ? 0
            : (activeIdx + delta + items.length) % items.length;
        itemRefs.current[nextIdx]?.focus();
      }
    };
    const onMouseDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('mousedown', onMouseDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('mousedown', onMouseDown);
    };
  }, [items.length, onClose]);

  if (items.length === 0) {
    return null;
  }

  const maxLeft =
    typeof window !== 'undefined'
      ? Math.max(VIEWPORT_PADDING, window.innerWidth - MENU_MIN_WIDTH - VIEWPORT_PADDING)
      : x;
  const maxTop =
    typeof window !== 'undefined'
      ? Math.max(
          VIEWPORT_PADDING,
          window.innerHeight - (items.length * ITEM_HEIGHT_PX + 12) - VIEWPORT_PADDING
        )
      : y;

  const clampedLeft = Math.max(VIEWPORT_PADDING, Math.min(x, maxLeft));
  const clampedTop = Math.max(VIEWPORT_PADDING, Math.min(y, maxTop));

  return (
    <div
      ref={menuRef}
      role="menu"
      aria-label="Cell actions"
      style={{ top: clampedTop, left: clampedLeft }}
      className="fixed z-50 min-w-[160px] rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md"
    >
      {items.map((item, idx) => (
        <button
          key={item.name}
          ref={(el) => {
            itemRefs.current[idx] = el;
          }}
          type="button"
          role="menuitem"
          onClick={() => {
            item.action();
            onClose();
          }}
          className="flex w-full items-center rounded-sm px-2.5 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground focus:bg-accent focus:text-accent-foreground focus:outline-none"
        >
          {item.name}
        </button>
      ))}
    </div>
  );
}
