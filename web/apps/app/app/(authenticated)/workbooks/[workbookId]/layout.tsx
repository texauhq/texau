"use client";

// @ts-ignore — CSS side-effect import for driver.js tour
import "driver.js/dist/driver.css";
import type { ReactNode } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useParams, usePathname, useRouter, useSearchParams } from "next/navigation";
import { useDispatch, useSelector } from "react-redux";
import { useWorkbookTableCreation, WorkbookTableIdsContext } from "@/hooks/useWorkbookTableCreation";
import type { ImportCreateRequest, Workbook, WorkspaceTable, WorkspaceTableItem } from "@/services/types";
import { useWorkbooksApi } from "@/services/workbooksApi";
import { clearHref } from "@/lib/gettingStarted";
import { useTablesApi } from "@/services/tablesApi";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import {
  setActiveWorkbook,
  setActiveWorkbookName,
  setActiveWorkbookDescription,
} from "@/store/slices/workbookSlice";
import { selectActiveWorkspace } from "@/store/selectors";
import { WorkbookTablesStrip } from "./[tableId]/components/TableTabs/ProspectDetailTable/components/WorkbookTablesStrip";
import { GuidedSourcesPanel, type GuidedOption } from "./[tableId]/components/TableTabs/ProspectDetailTable/components/GuidedSetupPanel";
import { TableSkeleton } from "./[tableId]/components/TableSkeleton";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { Input } from "@repo/design-system/components/ui/input";
import { Button } from "@repo/design-system/components/ui/button";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@repo/design-system/components/ui/alert-dialog";
import { Loader2 } from "lucide-react";
import { toast } from "@repo/design-system/components/ui/sonner";
import { LEAD_SEARCH_ACTION_ID } from "@/constants/actions";

/** Max length for table names entered on creation. */
const MAX_TABLE_NAME_LENGTH = 80;

/**
 * Resolve `onFound` as soon as an element is present. Checks immediately, on every DOM mutation,
 * and on a slow poll — the poll is the safety net for transitions a MutationObserver can miss
 * (e.g. a list→detail swap that mounts the target before the observer sees the mutation), which
 * is what left the guided tour stuck between the enrichment card and its Save button.
 * `finder` is a CSS selector or a function returning the element. Returns a disconnect handle.
 */
function waitForElement<T extends Element>(
  finder: string | (() => T | null | undefined),
  onFound: (el: T) => void,
): { disconnect: () => void } {
  const find = typeof finder === "string" ? () => document.querySelector<T>(finder) : finder;
  let done = false;
  let cancelled = false;
  let obs: MutationObserver | null = null;
  let poll: ReturnType<typeof setInterval> | null = null;
  const stop = () => {
    done = true;
    obs?.disconnect();
    if (poll) clearInterval(poll);
  };
  const disconnect = () => {
    cancelled = true;
    stop();
  };
  const check = () => {
    if (done) return;
    const el = find();
    if (!el) return;
    stop();
    // Defer to a fresh macrotask: this runs from a MutationObserver callback (a microtask),
    // and driver.js's highlight/overlay-redraw measures the DOM synchronously from there —
    // before the browser has settled the frame the mutation landed in, which occasionally
    // produced a broken overlay (no cutout, popover floating at a default fallback position)
    // even though the element genuinely exists by this point.
    setTimeout(() => {
      if (!cancelled) onFound(el);
    }, 0);
  };
  obs = new MutationObserver(check);
  obs.observe(document.body, { childList: true, subtree: true });
  poll = setInterval(check, 250);
  check();
  return { disconnect };
}

/**
 * Hide/show driver.js's own overlay + popover DOM without destroying the driver instance.
 * Used across a navigation gap: the current step's target element disappears (route change)
 * before the next step's target has mounted, and driver.js has no "pause" API — left alone it
 * keeps rendering a full-screen dark overlay with nothing to spotlight. We hide the chrome the
 * instant Save is clicked and reveal it again once the next step's element is found, right
 * before calling `drive()`/`moveNext()` to re-highlight it.
 */
function setTourChromeVisible(visible: boolean) {
  const display = visible ? "" : "none";
  const overlay = document.querySelector<HTMLElement>(".driver-overlay");
  const popover = document.getElementById("driver-popover-content");
  if (overlay) overlay.style.display = display;
  if (popover) popover.style.display = display;
}

/**
 * Fire `handler` once the *real* target element is clicked — whether that's the tester clicking
 * the actual highlighted button/option directly (driver.js exposes it through a cutout in its
 * overlay) or the popover's own Next button, which just forwards a synthetic click onto it.
 *
 * Delegates on `document` in the capture phase instead of attaching to the specific node
 * driver.js hands us in `onHighlightStarted`: that node reference can go stale if React
 * re-renders and swaps it before the click happens, and capture-phase delegation also fires
 * ahead of any bubble-phase `stopPropagation()` a component might call. `selector` is re-matched
 * via `closest()` on every click, so it doesn't matter which underlying node ends up handling it.
 */
function onRealClick(selector: string, handler: () => void): () => void {
  const listener = (e: MouseEvent) => {
    if ((e.target as HTMLElement | null)?.closest(selector)) {
      document.removeEventListener("click", listener, true);
      handler();
    }
  };
  document.addEventListener("click", listener, true);
  return () => document.removeEventListener("click", listener, true);
}

export default function WorkbookLayout({ children }: { children: ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const dispatch = useDispatch();
  const params = useParams() as { workbookId: string; tableId?: string };
  const workbookId = params.workbookId;
  const activeTableId = params.tableId;

  const activeWorkspace = useSelector(selectActiveWorkspace);
  const workspaceId = activeWorkspace?.id;

  const { getWorkbook, listWorkbooks, reorderTables, deleteWorkbook, isAuthReady: isWorkbookAuthReady } = useWorkbooksApi();
  const { createTable, updateTable, deleteTable, duplicateTable, getTables, isAuthReady: isTablesAuthReady } = useTablesApi();
  const { uploadImportFile, createImport } = useWorkspaceTablesApi();

  const [tables, setTables] = useState<WorkspaceTableItem[]>([]);
  const [hasLoadedOnce, setHasLoadedOnce] = useState(false);

  // Guided Setup is a BLOCKING create flow. Nothing is created up front — the table is
  // created only when the user picks an option, so abandoning the panel leaves no phantom
  // table. `guidedMode` distinguishes the workbook's first table (entered via
  // `?guided=1&newTable=...`, including resuming an empty workbook) from an additional table
  // ("+ New Table"); `pendingTableName` is the name the table will get on creation.
  const [guidedMode, setGuidedMode] = useState<"first" | "additional" | null>(null);
  const [pendingTableName, setPendingTableName] = useState("");
  const [isCreatingGuidedTable, setIsCreatingGuidedTable] = useState(false);
  // Table we've just created and are navigating to. Keeps the setup skeleton on screen through
  // the route change so the previously active table never flashes back in before the new one
  // loads. Cleared once the new table's route is active (below).
  const [pendingTableId, setPendingTableId] = useState<string | null>(null);
  const [isTourMode, setIsTourMode] = useState(false);
  // Holds driver.js instance for the layout-level guided tour (Lead Search → Save)
  const layoutTourDriverRef = useRef<any>(null);
  // Set true in step-1 onNextClick so handleGuidedDataSourceComplete skips destroying the driver
  const tourContinuesToEnrichmentRef = useRef(false);
  // Active element-wait handle for the current tour step — disconnected on step change and destroy
  const activeObserverRef = useRef<{ disconnect: () => void } | null>(null);
  const isDestroyingLayoutTourRef = useRef(false);
  // Unsubscribe for the current step's onRealClick delegation — disconnected on step change and
  // destroy so a step the tester backs out of (without clicking) never leaves a stale document
  // click listener around to double-fire later when the same selector is highlighted again.
  const activeClickUnsubRef = useRef<(() => void) | null>(null);

  // After a CSV import enqueues its job, show a brief "Import started" modal that counts down and
  // then redirects to the freshly created table (mirrors the legacy CSVImport modal).
  const [importEnqueued, setImportEnqueued] = useState<{
    tableId: string;
    message: string;
    secondsLeft: number;
  } | null>(null);

  // First-table entry: read the pending name from the URL, open the blocking panel, then
  // strip the params so a reload doesn't re-trigger it.
  useEffect(() => {
    if (searchParams.get("guided") !== "1") return;
    const newTable = searchParams.get("newTable");
    setPendingTableName(newTable?.trim() || "Table 1");
    setGuidedMode("first");
    if (searchParams.get("tour") === "1") setIsTourMode(true);
    const next = new URLSearchParams(searchParams.toString());
    next.delete("guided");
    next.delete("newTable");
    next.delete("tour");
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname);
  }, [searchParams, pathname, router]);

  // Layout tour: Lead Search → Save → Open Actions → search
  useEffect(() => {
    if (!isTourMode || guidedMode === null) return;
    let cancelled = false;

    const endTour = (drv: any) => {
      if (isDestroyingLayoutTourRef.current) return;
      isDestroyingLayoutTourRef.current = true;
      activeObserverRef.current?.disconnect();
      activeObserverRef.current = null;
      activeClickUnsubRef.current?.();
      activeClickUnsubRef.current = null;
      tourContinuesToEnrichmentRef.current = false;
      layoutTourDriverRef.current = null;
      setIsTourMode(false);
      setTourChromeVisible(true);
      drv?.destroy();
      isDestroyingLayoutTourRef.current = false;
    };

    const run = async () => {
      const { driver } = await import("driver.js");
      const d = driver({
        showProgress: false,
        allowClose: true,
        // Expanding the optional input/output panels can push the Save button below the fold —
        // let driver.js scroll each highlighted step into view instead of leaving it unreachable.
        smoothScroll: true,
        // Backdrop click must NOT end the tour — only the X (close) button does.
        // allowClose keeps the X working; a no-op overlayClickBehavior swallows scrim clicks.
        overlayClickBehavior: () => { },
        showButtons: ["next", "previous", "close"],
        // driver.js auto-focuses the first focusable element in the popover, which is
        // the close (X) button (it's inserted before the footer in the DOM). That makes
        // Enter act like a click on Close/skip instead of advancing the tour. Re-focus
        // Next so Enter matches what a user clicking through the tour would expect.
        // driver.js calls onPopoverRender BEFORE its own auto-focus, so refocusing here
        // synchronously gets immediately overwritten — defer to the next tick instead.
        onPopoverRender: (popover) => {
          setTimeout(() => popover.nextButton?.focus(), 0);
        },
        // Every step below declares its own onHighlightStarted (driver.js only calls the
        // step-level hook when present, never both) — each one disconnects any in-flight
        // element-wait itself before attaching its own click listener.
        steps: [
          {
            element: '[data-tour="lead-search-btn"]',
            popover: {
              title: "Find your first leads",
              description: "Click Next to open Lead Search with 25 results pre-filled.",
              nextBtnText: "Open lead search →",
              // First step — there's nothing before it to go back to.
              disableButtons: ["previous"],
              onNextClick: () => {
                // Just forward to a real click — see the matching comment on the Save step for
                // why the actual logic lives in the onHighlightStarted click listener instead.
                document.querySelector<HTMLButtonElement>('[data-tour="lead-search-btn"]')?.click();
              },
            },
            // Step-level onHighlightStarted shadows the global config-level one (driver.js only
            // calls one or the other), so replicate its "disconnect any in-flight element-wait"
            // cleanup here before attaching this step's own click listener.
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="lead-search-btn"]', () => {
                activeClickUnsubRef.current = null;
                // Land on the "add more input fields" button first — it mounts alongside the
                // Save button as part of the same form render, so its presence is just as good
                // a "form has loaded" signal.
                activeObserverRef.current = waitForElement('[data-tour="add-more-input-fields-btn"]', () => {
                  activeObserverRef.current = null;
                  d.moveNext();
                });
              });
            },
          },
          {
            element: '[data-tour="add-more-input-fields-btn"]',
            popover: {
              title: "More input fields available",
              description: "Lead Search supports 8 filters — click this or Next to see what else you can filter by.",
              nextBtnText: "Show inputs →",
              onNextClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="add-more-input-fields-btn"]')?.click();
              },
              // Landing on the Lead Search form is a one-way transition — the option list it
              // came from is gone. disableButtons only greys the button; driver.js's ArrowLeft
              // key handler ignores it, so the no-op onPrevClick is what actually blocks going
              // back (driver.js always routes back-navigation through onPrevClick when present).
              disableButtons: ["previous"],
              onPrevClick: () => {},
            },
            // Same nested-scroll-container fix as the optional-fields panel steps: the button
            // sits at the bottom edge of the form's own scroll area, right above the pinned
            // Save footer — driver.js's smoothScroll only scrolls the window, so it can end up
            // clipped there instead of fully visible.
            onHighlightStarted: (el) => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              el?.scrollIntoView({ block: "nearest" });
              activeClickUnsubRef.current = onRealClick('[data-tour="add-more-input-fields-btn"]', () => {
                activeClickUnsubRef.current = null;
                activeObserverRef.current = waitForElement('[data-tour="input-optional-fields-panel"]', () => {
                  activeObserverRef.current = null;
                  d.moveNext();
                });
              });
            },
          },
          {
            element: '[data-tour="input-optional-fields-panel"]',
            popover: {
              title: "Extra filters",
              description: "Narrow your search by location, seniority, company name, domain, industry, and keywords.",
              nextBtnText: "Next →",
              onNextClick: () => d.moveNext(),
              // Toggling it closed again puts the form back the way step 1 left it.
              onPrevClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="add-more-input-fields-btn"]')?.click();
                d.drive(1);
              },
            },
            // The panel sits inside the form's own scroll container; driver.js's smoothScroll only
            // checks the window viewport, so a panel clipped behind the sticky Save footer never
            // gets scrolled into view. scrollIntoView handles nested scroll containers.
            onHighlightStarted: (el) => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = null;
              el?.scrollIntoView({ block: "nearest" });
            },
          },
          {
            element: '[data-tour="add-more-output-fields-btn"]',
            popover: {
              title: "More output columns available",
              description: "You can pull in extra profile fields too — click this or Next to see them.",
              nextBtnText: "Show outputs →",
              onNextClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="add-more-output-fields-btn"]')?.click();
              },
              onPrevClick: () => d.drive(2),
            },
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="add-more-output-fields-btn"]', () => {
                activeClickUnsubRef.current = null;
                activeObserverRef.current = waitForElement('[data-tour="output-optional-fields-panel"]', () => {
                  activeObserverRef.current = null;
                  d.moveNext();
                });
              });
            },
          },
          {
            element: '[data-tour="output-optional-fields-panel"]',
            popover: {
              title: "Extra output columns",
              description: "Pull in additional profile fields as their own columns.",
              nextBtnText: "Next →",
              onNextClick: () => d.moveNext(),
              // Toggling it closed again puts the form back the way step 3 left it.
              onPrevClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="add-more-output-fields-btn"]')?.click();
                d.drive(3);
              },
            },
            // Same nested-scroll-container fix as the input panel step above.
            onHighlightStarted: (el) => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = null;
              el?.scrollIntoView({ block: "nearest" });
            },
          },
          {
            element: '[data-tour="datasource-save-btn"]',
            popover: {
              title: "Save your data source",
              description: "We've pre-filled 25 leads to get you started. Click Save to import them.",
              nextBtnText: "Save & Continue →",
              onNextClick: () => {
                // Just forward to a real click — the actual "continue tour" bookkeeping lives in
                // the onHighlightStarted click listener below, since driver.js highlights the real
                // button by cutting a hole in its overlay around it, leaving it directly clickable.
                // If we only hooked this popover's own Next button, a tester clicking the real Save
                // button underneath instead would save for real but skip setting the flag —
                // handleGuidedDataSourceComplete would then see it unset and silently end the tour.
                document.querySelector<HTMLButtonElement>('[data-tour="datasource-save-btn"]')?.click();
              },
              // Same screen as the previous step and nothing changed on the way here (step 4→5
              // is a bare moveNext) — so don't close the optional panels: step 4's target IS the
              // output-optional-fields-panel, and closing it right before drive(4) leaves
              // driver.js with nothing to highlight (popover floats unanchored mid-screen).
              onPrevClick: () => d.drive(4),
            },
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="datasource-save-btn"]', () => {
                activeClickUnsubRef.current = null;
                // Trigger the save (import) API. The popover stays on the now-loading Save
                // button; the tour resumes on the enrichment step from
                // handleGuidedDataSourceComplete — the save's success callback — so we never
                // advance until the import actually succeeded.
                tourContinuesToEnrichmentRef.current = true;
                // The Save button is about to disappear under the table-loading navigation, and
                // driver.js has nothing valid to spotlight until the destination table's Actions
                // button mounts — hide its overlay/popover rather than leaving a solid dark
                // screen up for however long that load takes. Revealed again in
                // handleGuidedDataSourceComplete once the next step's target exists.
                setTourChromeVisible(false);
              });
            },
          },
          {
            element: '[data-tour="add-enrichment-btn"]',
            popover: {
              title: "Explore Actions",
              description: "Click the button or Next to open Actions, where you can search hundreds of enrichments, scrapers, and tools.",
              nextBtnText: "Open Actions →",
              // We've just navigated to a brand new table — there's no previous-step UI left to
              // restore, so disable rather than have Previous silently kill the tour. The no-op
              // onPrevClick also blocks ArrowLeft, which driver.js routes past disabled buttons.
              disableButtons: ["previous"],
              onPrevClick: () => {},
              onNextClick: () => {
                // Just forward to a real click — see the matching comment on the Save step for
                // why the actual logic lives in the onHighlightStarted click listener instead.
                document.querySelector<HTMLButtonElement>('[data-tour="add-enrichment-btn"]')?.click();
              },
            },
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="add-enrichment-btn"]', () => {
                activeClickUnsubRef.current = null;
                activeObserverRef.current = waitForElement('[data-tour="actions-search-input"]', (input) => {
                  activeObserverRef.current = null;
                  // React controlled inputs ignore a plain `.value =` assignment — go through the
                  // native setter so the onChange handler (and its debounced search) actually fires.
                  const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value')?.set;
                  setter?.call(input, 'Enrich Profile');
                  input.dispatchEvent(new Event('input', { bubbles: true }));
                  activeObserverRef.current = waitForElement('[data-tour="actions-first-result"]', () => {
                    activeObserverRef.current = null;
                    d.moveNext();
                  });
                });
              });
            },
          },
          {
            element: '[data-tour="actions-first-result"]',
            popover: {
              title: "Enrich your leads",
              description: "This action enriches each profile with more data. Click it or Next to select it.",
              nextBtnText: "Select →",
              onNextClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="actions-first-result"]')?.click();
              },
              // Step 6's target (the Add-enrichment button) unmounts while the Actions panel is
              // open — close the panel through its real X button and wait for the button to
              // remount before stepping back, or driver.js has nothing to anchor the popover to.
              onPrevClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="actions-panel-close-btn"]')?.click();
                activeObserverRef.current?.disconnect();
                activeObserverRef.current = waitForElement('[data-tour="add-enrichment-btn"]', () => {
                  activeObserverRef.current = null;
                  d.drive(6);
                });
              },
            },
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="actions-first-result"]', () => {
                activeClickUnsubRef.current = null;
                // Driving the actual dropdown open→pick "Profile Url" as two visible
                // tour steps turned out unreliable — Radix's Select item doesn't dispatch a plain
                // bubbling click our delegated listener could catch, so selecting it (via the
                // tour's own button or a real click) never advanced the tour. Simplest fix: do the
                // mapping ourselves, silently, right here, then jump straight to Save.
                activeObserverRef.current = waitForElement<HTMLElement>('[data-tour="action-input-select-trigger"]', (trigger) => {
                  activeObserverRef.current = null;
                  trigger.click();
                  activeObserverRef.current = waitForElement<HTMLElement>('[data-tour="action-input-select-profile-url-option"]', (option) => {
                    activeObserverRef.current = null;
                    option.click();
                    activeObserverRef.current = waitForElement('[data-tour="action-save-btn"]', () => {
                      activeObserverRef.current = null;
                      d.moveNext();
                    });
                  });
                });
              });
            },
          },
          {
            element: '[data-tour="action-save-btn"]',
            popover: {
              title: "Save the enrichment",
              description: "Click Save to add this column to your table.",
              nextBtnText: "Save →",
              onNextClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="action-save-btn"]')?.click();
              },
              // Going back means leaving the detail view — use the panel's real back button so
              // the list is actually showing again by the time we re-highlight its result card.
              onPrevClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="actions-panel-back-btn"]')?.click();
                activeObserverRef.current = waitForElement('[data-tour="actions-first-result"]', () => {
                  activeObserverRef.current = null;
                  d.drive(7);
                });
              },
            },
            onHighlightStarted: (el) => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              // Same nested-scroll-container fix as the optional-fields panel steps: the button
              // lives inside the Actions panel's own scroll area, which driver.js won't scroll.
              el?.scrollIntoView({ block: "nearest" });
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="action-save-btn"]', () => {
                activeClickUnsubRef.current = null;
                // Saving closes the Actions panel and refreshes the table's columns — the Run
                // button only becomes enabled once that refresh sees the new processor column,
                // so wait for it to actually be clickable rather than just present in the DOM.
                activeObserverRef.current = waitForElement(
                  () => {
                    const runBtn = document.querySelector<HTMLButtonElement>('[data-tour="run-table-btn"]');
                    return runBtn && !runBtn.disabled ? runBtn : null;
                  },
                  () => {
                    activeObserverRef.current = null;
                    d.moveNext();
                  },
                );
              });
            },
          },
          {
            element: '[data-tour="run-table-btn"]',
            popover: {
              title: "Run it",
              description: "Click Run or Next to fetch results for your new column.",
              nextBtnText: "Run →",
              // The save already went through and the panel is closed — nothing left to undo.
              // The no-op onPrevClick also blocks ArrowLeft, which driver.js routes past
              // disabled buttons (a bare disableButtons let ← navigate back to the now-gone
              // "Save the enrichment" target, leaving its popover floating unanchored).
              disableButtons: ["previous"],
              onPrevClick: () => {},
              onNextClick: () => {
                document.querySelector<HTMLButtonElement>('[data-tour="run-table-btn"]')?.click();
              },
            },
            onHighlightStarted: () => {
              activeObserverRef.current?.disconnect();
              activeObserverRef.current = null;
              activeClickUnsubRef.current?.();
              activeClickUnsubRef.current = onRealClick('[data-tour="run-table-btn"]', () => {
                activeClickUnsubRef.current = null;
                endTour(d);
              });
            },
          },
        ],
        onDestroyStarted: () => endTour(d),
      });
      layoutTourDriverRef.current = d;
      isDestroyingLayoutTourRef.current = false;
      d.drive(0);
    };

    const t0 = setTimeout(() => { if (!cancelled) run(); }, 400);

    return () => {
      cancelled = true;
      clearTimeout(t0);
    };
  }, [isTourMode, guidedMode]);

  // Resume Guided Setup for an empty workbook (e.g. the user abandoned setup earlier and
  // came back). A workbook only ever has zero tables via that path — deleting the last table
  // deletes the workbook — so zero tables reliably means "setup was never completed".
  useEffect(() => {
    if (!hasLoadedOnce) return;
    if (guidedMode !== null) return;
    if (tables.length > 0) return;
    // Don't re-open Guided Setup while a just-finished import is redirecting to its new table:
    // the backend created that table, so our local `tables` is briefly still empty here.
    if (pendingTableId !== null || importEnqueued !== null) return;
    setPendingTableName("Table 1");
    setGuidedMode("first");
  }, [hasLoadedOnce, guidedMode, tables.length, pendingTableId, importEnqueued]);

  // Once navigation reaches the freshly created table, drop the transition skeleton. The new
  // table's own initial load renders the same TableSkeleton, so the handoff is seamless.
  useEffect(() => {
    if (pendingTableId && activeTableId === pendingTableId) {
      setPendingTableId(null);
    }
  }, [activeTableId, pendingTableId]);

  const [addDialogOpen, setAddDialogOpen] = useState(false);
  const [addName, setAddName] = useState("");

  const [renameDialog, setRenameDialog] = useState<{ open: boolean; tableId: string | null; name: string }>({
    open: false,
    tableId: null,
    name: "",
  });
  const [isRenaming, setIsRenaming] = useState(false);

  const [removeDialog, setRemoveDialog] = useState<{ open: boolean; tableId: string | null; isLastTable: boolean }>({
    open: false,
    tableId: null,
    isLastTable: false,
  });
  const [isRemoving, setIsRemoving] = useState(false);

  const [isDuplicating, setIsDuplicating] = useState(false);
  // Synchronous guard: isDuplicating only flips after a re-render, so a double click can pass it twice.
  const duplicatingRef = useRef(false);
  // Table created by resolveGuidedTableId before the data-source save finishes. Cancel opens it.
  const guidedCreatedTableIdRef = useRef<string | null>(null);
  const [moveDialog, setMoveDialog] = useState<{ open: boolean; tableId: string | null; tableName: string }>({
    open: false,
    tableId: null,
    tableName: "",
  });
  const [moveWorkbooks, setMoveWorkbooks] = useState<Workbook[]>([]);
  const [isLoadingMoveWorkbooks, setIsLoadingMoveWorkbooks] = useState(false);
  const [selectedMoveWorkbookId, setSelectedMoveWorkbookId] = useState<string>("");
  const [isMoving, setIsMoving] = useState(false);

  useEffect(() => {
    dispatch(setActiveWorkbook(workbookId));
  }, [dispatch, workbookId]);

  const isWorkbookPage = pathname === `/workbooks/${workbookId}`;
  const tableListRequest = useRef(0);
  const mergeCreatedTables = useWorkbookTableCreation(workbookId, setTables, () => {
    void fetchWorkbookTables();
  });
  const fetchWorkbookTables = useCallback(async () => {
    if (!isWorkbookAuthReady || !isTablesAuthReady) return;
    const request = ++tableListRequest.current;
    try {
      // The tables list endpoint is a pure read. getWorkbook(includeTables) provisions a default table.
      const listPage = (page: number) => getTables({ workbookId, page, limit: 100, sortBy: "createdAt", sortOrder: "asc" });
      const [wb, first] = await Promise.all([getWorkbook(workbookId, { skipNotFoundToast: isWorkbookPage }), listPage(1)]);
      const wbTables = [...(first.data ?? [])];
      for (let page = 2; page <= (first.pagination?.totalPages ?? 1); page++) {
        if (request !== tableListRequest.current) return;
        wbTables.push(...((await listPage(page)).data ?? []));
      }
      if (request !== tableListRequest.current) return;
      wbTables.sort(
        (a, b) =>
          (a.workbookOrder ?? Number.MAX_SAFE_INTEGER) - (b.workbookOrder ?? Number.MAX_SAFE_INTEGER),
      );
      setTables(mergeCreatedTables(wbTables));
      dispatch(setActiveWorkbookName(wb.name ?? null));
      dispatch(setActiveWorkbookDescription(wb.description ?? null));
      setHasLoadedOnce(true);
    } catch {
      // Keep the last known list on a failed refresh.
    }
  }, [getWorkbook, getTables, isWorkbookAuthReady, isTablesAuthReady, isWorkbookPage, workbookId, mergeCreatedTables, dispatch]);

  useEffect(() => {
    setTables([]);
    setHasLoadedOnce(false);
  }, [workbookId]);

  useEffect(() => {
    void fetchWorkbookTables();
    return () => { tableListRequest.current += 1; };
  }, [fetchWorkbookTables]);

  const tableIds = useMemo(
    () => hasLoadedOnce ? new Set(tables.map(table => table.id)) : null,
    [hasLoadedOnce, tables],
  );

  const chips = useMemo(
    () =>
      tables.map((t) => ({
        id: t.id,
        name: t.name,
        isActive: t.id === activeTableId,
      })),
    [activeTableId, tables],
  );

  const onSelectTable = useCallback(
    (id: string) => {
      router.push(`/workbooks/${workbookId}/${id}`);
    },
    [router, workbookId],
  );

  // Suggest the next "Table N" name that isn't already taken, so the modal opens
  // pre-filled with a sensible default the user can accept or overwrite.
  const nextDefaultTableName = useCallback(() => {
    const existing = new Set(tables.map((t) => t.name.trim().toLowerCase()));
    let n = tables.length + 1;
    while (existing.has(`table ${n}`.toLowerCase())) n += 1;
    return `Table ${n}`;
  }, [tables]);

  const onAddTable = useCallback(() => {
    setAddName(nextDefaultTableName());
    setAddDialogOpen(true);
  }, [nextDefaultTableName]);

  // "+ New Table" no longer creates the table immediately. It captures the name and opens
  // the blocking Guided Setup panel; the table is created when an option is picked.
  const onConfirmAdd = useCallback(() => {
    if (!workspaceId) {
      toast.error("No workspace selected");
      return;
    }
    if (!addName.trim()) return;
    setPendingTableName(addName.trim());
    setGuidedMode("additional");
    setAddDialogOpen(false);
  }, [addName, workspaceId]);

  /**
   * Create (or reuse+rename) the guided table and return its id — without navigating. For the
   * workbook's first table the backend may have already created a default table (or one may exist
   * from resuming an empty workbook); if so we reuse and rename it rather than creating a duplicate.
   * Throws on API failure so callers can surface an error.
   */
  const createGuidedTable = useCallback(async (opts?: { createDefaults?: boolean }): Promise<string | null> => {
    if (!workspaceId) {
      toast.error("No workspace selected");
      return null;
    }
    if (!isTablesAuthReady) {
      toast.error("Authentication is not ready");
      return null;
    }
    const name = pendingTableName.trim() || "Table 1";
    if (guidedMode === "first" && tables.length > 0) {
      const existing = tables[0];
      if (existing.name !== name) {
        await updateTable(existing.id, { name });
        setTables((prev) => prev.map((t) => (t.id === existing.id ? { ...t, name } : t)));
      }
      return existing.id;
    }
    const res = await createTable({ workspaceId, workbookId, name }, opts);
    const created = res.data;
    setTables((prev) => [...prev, created]);
    return created.id;
  }, [workspaceId, isTablesAuthReady, pendingTableName, guidedMode, tables, updateTable, createTable, workbookId]);

  const handleGuidedSelect = useCallback(
    async (option: GuidedOption) => {
      // "crm" / "lead-search" / "csv" / "copy" / "webhook" are handled entirely inside
      // GuidedSourcesPanel (in-panel sub-views that defer table creation to their own save step);
      // only "empty" reaches this handler, which creates the table up front and navigates away.
      if (!workspaceId) {
        toast.error("No workspace selected");
        return;
      }
      if (!isTablesAuthReady || isCreatingGuidedTable) return;

      setIsCreatingGuidedTable(true);
      try {
        const newTableId = await createGuidedTable();
        if (!newTableId) return;

        // Keep the skeleton up across the route change to the new table (no old-table flash).
        setPendingTableId(newTableId);
        setGuidedMode(null);
        setPendingTableName("");
        const suffix = option === "empty" ? "" : `?guidedOpen=${option}`;
        router.push(`/workbooks/${workbookId}/${newTableId}${suffix}`);
      } catch (e: unknown) {
        const err = e as { status?: number };
        toast.error(err?.status === 400 ? "A workbook is required to create a table" : "Failed to create table");
      } finally {
        setIsCreatingGuidedTable(false);
      }
    },
    [workspaceId, isTablesAuthReady, isCreatingGuidedTable, createGuidedTable, workbookId, router],
  );

  /**
   * Deferred table creation for the CRM / Lead Search flows: called by the DataSource modal when
   * the user hits Save (after the form is valid). Creates the table and returns its id so the modal
   * can add the data-source column to it. Returns null (and toasts) on failure so the save aborts.
   */
  const resolveGuidedTableId = useCallback(async (): Promise<string | null> => {
    try {
      // Keep the backend defaults (a starter column + row): a 0-row CRM/Lead Search table sits
      // empty until its job finishes (which can itself fail to ever start), and the live table
      // view's SSE refresh loop reacts to a 0-row table by re-fetching rows non-stop — the same
      // failure mode resolveGuidedWebhookTableId below is written to avoid. DataSourceDetail
      // removes the stray default column once the real datasource column exists.
      const id = await createGuidedTable();
      if (id) guidedCreatedTableIdRef.current = id;
      return id;
    } catch (e: unknown) {
      const err = e as { status?: number };
      toast.error(err?.status === 400 ? "A workbook is required to create a table" : "Failed to create table");
      return null;
    }
  }, [createGuidedTable]);

  /**
   * Deferred table creation for the guided Webhook flow: called by GuidedWebhookFlow when the user
   * saves the webhook. Unlike CRM/Lead Search this keeps the backend defaults (a default column +
   * one row) — an incoming-webhook table would otherwise sit permanently empty (0 rows), which the
   * live table view's SSE refresh loop reacts to by re-fetching rows non-stop.
   */
  const resolveGuidedWebhookTableId = useCallback(async (): Promise<string | null> => {
    try {
      return await createGuidedTable();
    } catch (e: unknown) {
      const err = e as { status?: number };
      toast.error(err?.status === 400 ? "A workbook is required to create a table" : "Failed to create table");
      return null;
    }
  }, [createGuidedTable]);

  /**
   * Cancel Guided Setup. Nothing is created until a deferred save calls resolveGuidedTableId.
   * If that already created a table, open it instead of discarding the user. Otherwise:
   * - "additional": the workbook already has tables — just dismiss the panel and stay on the
   *   current table.
   * - "first": the workbook is empty (nothing to fall back to), so leave for the workbooks list.
   *   The empty workbook is intentionally kept; the resume effect will re-open Guided Setup next
   *   time this workbook is opened.
   */
  const handleGuidedCancel = useCallback(() => {
    if (isCreatingGuidedTable) return;
    const createdId = guidedCreatedTableIdRef.current;
    guidedCreatedTableIdRef.current = null;
    const wasFirst = guidedMode === "first";
    // Cancelling (the panel's own X, or the persistent "Skip") ends the guided tour too, if one
    // is active — otherwise its driver instance is left dangling with nothing left to highlight.
    if (layoutTourDriverRef.current) {
      layoutTourDriverRef.current.destroy();
    }
    setGuidedMode(null);
    setPendingTableName("");
    if (createdId) {
      setPendingTableId(createdId);
      router.push(`/workbooks/${workbookId}/${createdId}`);
      window.dispatchEvent(new CustomEvent("texau:table-refresh", { detail: { tableId: createdId } }));
      return;
    }
    if (wasFirst) {
      router.push("/workbooks");
    }
  }, [isCreatingGuidedTable, guidedMode, router, workbookId]);

  /**
   * Persistent "Skip tour" — available at every single tour step, not just while Guided Setup's
   * own panel is open. Early steps (Guided Setup still showing) reuse handleGuidedCancel as-is
   * (closes the panel; opens the table if a deferred save already created one). Later steps (already on
   * the real table — Actions panel, Save, Run) have nothing to abandon, so just end the tour and
   * leave the user where they are.
   */
  const handleSkipTour = useCallback(() => {
    if (guidedMode !== null) {
      handleGuidedCancel();
      return;
    }
    if (layoutTourDriverRef.current) {
      layoutTourDriverRef.current.destroy();
    }
    setIsTourMode(false);
  }, [guidedMode, handleGuidedCancel]);

  useEffect(() => {
    if (!isTourMode) return;

    const onSkipPointerDown = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      const isSkipTarget = Boolean(target?.closest('[data-tour-skip-button="true"]'));
      // Fallback for when driver.js's overlay intercepts the pointer event before it reaches the
      // button (event.target ends up being the overlay, not the button): hit-test against the
      // button's own live bounding box rather than a hard-coded pixel region, which would drift
      // out of sync with the button's actual rendered size/position.
      const skipRect = document.querySelector('[data-tour-skip-button="true"]')?.getBoundingClientRect();
      const isInSkipHitArea = Boolean(
        skipRect &&
        event.clientX >= skipRect.left && event.clientX <= skipRect.right &&
        event.clientY >= skipRect.top && event.clientY <= skipRect.bottom
      );

      if (!isSkipTarget && !isInSkipHitArea) return;

      event.preventDefault();
      event.stopImmediatePropagation();
      handleSkipTour();
    };

    document.addEventListener("pointerdown", onSkipPointerDown, true);
    return () => document.removeEventListener("pointerdown", onSkipPointerDown, true);
  }, [isTourMode, handleSkipTour]);

  /**
   * After a CRM / Lead Search data source is saved onto the freshly created table, close the
   * guided flow and open the new table.
   */
  const handleGuidedDataSourceComplete = useCallback(
    (
      newTableId?: string,
      runInfo?: { columnId: string; jobId: string },
      webhookConfigId?: string,
    ) => {
      guidedCreatedTableIdRef.current = null;
      const continueTour = tourContinuesToEnrichmentRef.current;
      tourContinuesToEnrichmentRef.current = false;

      if (!continueTour) {
        layoutTourDriverRef.current?.destroy();
        layoutTourDriverRef.current = null;
        setIsTourMode(false);
      }
      if (newTableId) {
        setPendingTableId(newTableId);
      }
      setGuidedMode(null);
      setPendingTableName("");
      if (newTableId) {
        // Hand the running column+job to the destination table (one-shot, stripped on arrival) so
        // it shows the running loader and polls to completion — same as the in-table CRM run. For
        // the webhook flow, carry the new webhook's id so the table auto-opens the Edit Incoming
        // Webhook view and shows its URL (runInfo and webhookConfigId are mutually exclusive).
        const params = new URLSearchParams();
        if (runInfo) {
          params.set("runColumnId", runInfo.columnId);
          params.set("runJobId", runInfo.jobId);
        }
        if (webhookConfigId) {
          params.set("editWebhook", webhookConfigId);
        }
        const query = params.toString() ? `?${params.toString()}` : "";
        router.push(`/workbooks/${workbookId}/${newTableId}${query}`);
        // The data-source column was just added to this table. If we navigated back to the table
        // already on screen (guided "first" reuses the existing table), the route didn't change,
        // so tell it to refetch its columns/rows rather than showing the pre-datasource schema.
        window.dispatchEvent(new CustomEvent("texau:table-refresh", { detail: { tableId: newTableId } }));
      }

      // Tour continuation: this fires only after the save/import API has resolved OK. Wait for
      // the new table's Add Enrichment button to mount after navigation, then drive the tour
      // onto it (drive(6) re-runs onHighlightStarted, which wires up the enrichment observer).
      if (continueTour) {
        const d = layoutTourDriverRef.current;
        if (d) {
          activeObserverRef.current = waitForElement('[data-tour="add-enrichment-btn"]', () => {
            activeObserverRef.current = null;
            setTourChromeVisible(true);
            d.drive(6);
          });
        }
      }
    },
    [router, workbookId],
  );

  /**
   * CSV flow. The embedded CSV panel view calls this on final import. A single `/imports/create`
   * call does everything: passed a `workbookId` + `tableName` (and no `targetTableId`), the backend
   * creates the table, its columns (named from each mapping's `displayName`), and the rows, then
   * echoes back the new `tableId` — no separate createTable round-trip. We navigate to that id.
   *
   * The one exception is resuming an empty workbook where a table already exists (`guidedMode ===
   * "first" && tables.length > 0`): import into it via `targetTableId` so we don't strand a phantom
   * empty table, and navigate to that known id.
   */
  const handleGuidedCsvImportComplete = useCallback(
    async (importRequest: Omit<ImportCreateRequest, "workspaceId">) => {
      const name = pendingTableName.trim() || "Table 1";
      const existingFirstTableId =
        guidedMode === "first" && tables.length > 0 ? tables[0].id : undefined;

      const { fileId, columnMappings } = importRequest;
      const response = await createImport(
        existingFirstTableId
          ? { fileId, columnMappings, targetTableId: existingFirstTableId }
          : { fileId, columnMappings, workbookId, tableName: name },
      );

      // The import endpoint is a pass-through to the core API, so the new table's id can arrive
      // under a few shapes. Read it defensively before falling back to the reused table's id.
      const created = response as typeof response & {
        id?: string;
        tableInstanceId?: string;
        data?: { tableId?: string; id?: string; tableInstanceId?: string };
      };
      const newTableId =
        created.tableId ??
        created.id ??
        created.tableInstanceId ??
        created.data?.tableId ??
        created.data?.id ??
        created.data?.tableInstanceId ??
        existingFirstTableId;
      if (!newTableId) return;

      setPendingTableId(newTableId);
      setGuidedMode(null);
      setPendingTableName("");
      // The table was created by the import on the backend, so refresh the strip to include it.
      await fetchWorkbookTables();
      // Surface the "job enqueued" modal, then count down and redirect (below).
      setImportEnqueued({
        tableId: newTableId,
        message: response.message ?? "Import job enqueued successfully",
        secondsLeft: 3,
      });
    },
    [createImport, pendingTableName, guidedMode, tables, fetchWorkbookTables],
  );

  // Redirect to the imported table once the "Import started" countdown reaches zero.
  const goToImportedTable = useCallback(() => {
    setImportEnqueued((prev) => {
      if (prev) router.push(`/workbooks/${workbookId}/${prev.tableId}`);
      return null;
    });
  }, [router, workbookId]);

  useEffect(() => {
    if (!importEnqueued) return;
    const id = setTimeout(() => {
      // From the last second, redirect straight away — don't render a trailing "…in 0…" frame.
      if (importEnqueued.secondsLeft <= 1) {
        goToImportedTable();
      } else {
        setImportEnqueued((prev) => (prev ? { ...prev, secondsLeft: prev.secondsLeft - 1 } : null));
      }
    }, 1000);
    return () => clearTimeout(id);
  }, [importEnqueued, goToImportedTable]);

  /**
   * After "Get data from existing table" creates the new table, close the guided flow, refresh
   * the strip from the backend (the source of truth for which workbook it landed in), and open
   * it. The backend assigns the workbook; we honor `workbookId` from the response if present.
   */
  const handleCopyComplete = useCallback(
    async (newTable: WorkspaceTable) => {
      setPendingTableId(newTable.id);
      setGuidedMode(null);
      setPendingTableName("");
      const targetWorkbookId =
        (newTable as WorkspaceTable & { workbookId?: string }).workbookId ?? workbookId;
      await fetchWorkbookTables();
      router.push(`/workbooks/${targetWorkbookId}/${newTable.id}`);
    },
    [workbookId, router, fetchWorkbookTables],
  );

  const onRenameTable = useCallback(
    (id: string) => {
      const t = tables.find((x) => x.id === id);
      setRenameDialog({ open: true, tableId: id, name: t?.name ?? "" });
    },
    [tables],
  );

  const onConfirmRename = useCallback(async () => {
    if (!renameDialog.tableId) return;
    if (!renameDialog.name.trim()) return;
    if (!isTablesAuthReady) return;

    setIsRenaming(true);
    try {
      const nextName = renameDialog.name.trim();
      await updateTable(renameDialog.tableId, { name: nextName });
      setTables((prev) =>
        prev.map((t) => (t.id === renameDialog.tableId ? { ...t, name: nextName } : t)),
      );

      // Keep the table header in sync (ProspectDetailTable owns its own tableData state).
      if (renameDialog.tableId === activeTableId) {
        window.dispatchEvent(
          new CustomEvent("texau:table-renamed", {
            detail: { tableId: renameDialog.tableId, name: nextName },
          }),
        );
      }
      setRenameDialog({ open: false, tableId: null, name: "" });
    } catch {
      toast.error("Failed to rename table");
    } finally {
      setIsRenaming(false);
    }
  }, [activeTableId, isTablesAuthReady, renameDialog.name, renameDialog.tableId, updateTable]);

  const onDeleteTable = useCallback((id: string) => {
    setRemoveDialog({ open: true, tableId: id, isLastTable: tables.length === 1 });
  }, [tables.length]);

  const onDuplicateTable = useCallback(
    async (id: string) => {
      if (!isTablesAuthReady || duplicatingRef.current || isDuplicating) return;
      duplicatingRef.current = true;
      setIsDuplicating(true);
      try {
        const res = await duplicateTable(id);
        const created = res.data;
        setTables((prev) => {
          const next = [...prev, created];
          next.sort(
            (a, b) =>
              (a.workbookOrder ?? Number.MAX_SAFE_INTEGER) - (b.workbookOrder ?? Number.MAX_SAFE_INTEGER),
          );
          return next;
        });
        toast.success(`Duplicated as "${created.name}"`);
        router.push(`/workbooks/${workbookId}/${created.id}`);
      } catch (e: unknown) {
        const err = e as { message?: string };
        toast.error(err?.message || "Failed to duplicate table");
      } finally {
        duplicatingRef.current = false;
        setIsDuplicating(false);
      }
    },
    [duplicateTable, isDuplicating, isTablesAuthReady, router, workbookId],
  );

  const onMoveTable = useCallback(
    async (id: string) => {
      const target = tables.find((t) => t.id === id);
      setMoveDialog({ open: true, tableId: id, tableName: target?.name ?? "" });
      setSelectedMoveWorkbookId("");
      if (!isWorkbookAuthReady) return;
      setIsLoadingMoveWorkbooks(true);
      try {
        const res = await listWorkbooks({ page: 1, limit: 100 });
        const others = (res.data ?? []).filter((wb) => wb.id !== workbookId);
        setMoveWorkbooks(others);
        if (others.length > 0) {
          setSelectedMoveWorkbookId(others[0].id);
        }
      } catch {
        toast.error("Failed to load workbooks");
        setMoveWorkbooks([]);
      } finally {
        setIsLoadingMoveWorkbooks(false);
      }
    },
    [isWorkbookAuthReady, listWorkbooks, tables, workbookId],
  );

  const onConfirmMove = useCallback(async () => {
    if (!moveDialog.tableId || !selectedMoveWorkbookId || !isTablesAuthReady || isMoving) return;
    setIsMoving(true);
    try {
      await updateTable(moveDialog.tableId, { workbookId: selectedMoveWorkbookId });
      const targetWb = moveWorkbooks.find((wb) => wb.id === selectedMoveWorkbookId);
      const movedId = moveDialog.tableId;
      const remaining = tables.filter((t) => t.id !== movedId);
      setTables(remaining);
      setMoveDialog({ open: false, tableId: null, tableName: "" });
      toast.success(targetWb ? `Moved to "${targetWb.name}"` : "Table moved to workbook");
      if (movedId === activeTableId || remaining.length === 0) {
        router.push(`/workbooks/${selectedMoveWorkbookId}/${movedId}`);
      }
    } catch (e: unknown) {
      const err = e as { message?: string };
      toast.error(err?.message || "Failed to move table");
    } finally {
      setIsMoving(false);
    }
  }, [
    activeTableId,
    isMoving,
    isTablesAuthReady,
    moveDialog.tableId,
    moveWorkbooks,
    router,
    selectedMoveWorkbookId,
    tables,
    updateTable,
  ]);

  const onExportTemplate = useCallback(
    (id: string) => {
      if (id === activeTableId) {
        window.dispatchEvent(new CustomEvent("texau:open-save-template", { detail: { tableId: id } }));
      } else {
        router.push(`/workbooks/${workbookId}/${id}?exportTemplate=1`);
      }
    },
    [activeTableId, router, workbookId],
  );

  const onReorderTables = useCallback(
    async (newOrderIds: string[]) => {
      if (!isWorkbookAuthReady) return;

      const prev = tables;
      const next = newOrderIds
        .map((id, idx) => {
          const found = prev.find((t) => t.id === id);
          return found ? { ...found, workbookOrder: idx } : null;
        })
        .filter(Boolean) as WorkspaceTableItem[];

      setTables(next);

      try {
        await reorderTables(
          workbookId,
          newOrderIds.map((id, idx) => ({ tableId: id, order: idx })),
        );
      } catch {
        setTables(prev);
        toast.error("Failed to reorder tables");
      }
    },
    [isWorkbookAuthReady, reorderTables, tables, workbookId],
  );

  const onConfirmRemove = useCallback(async () => {
    if (!removeDialog.tableId) return;
    if (!isTablesAuthReady) return;

    // Comment 1 fix: compute isLastTable from current `tables` at confirm time,
    // not from removeDialog.isLastTable which was captured when the dialog opened.
    const isLastTable = tables.length === 1;

    setIsRemoving(true);
    try {
      await deleteTable(removeDialog.tableId);
      clearHref(workspaceId ?? "", removeDialog.tableId);

      if (isLastTable) {
        // TODO: verify whether DELETE /workbooks/:id cascades table deletion on the
        // backend. If it does, the deleteTable call above is redundant for this path
        // and we can simplify to a single deleteWorkbook call, eliminating the
        // partial-failure window where the table is gone but the workbook remains.
        await deleteWorkbook(workbookId);
        clearHref(workspaceId ?? "", workbookId);
        setRemoveDialog({ open: false, tableId: null, isLastTable: false });
        router.replace("/workbooks");
        return;
      }

      setTables((prev) => prev.filter((t) => t.id !== removeDialog.tableId));
      setRemoveDialog({ open: false, tableId: null, isLastTable: false });

      if (removeDialog.tableId === activeTableId) {
        const remaining = tables.filter((t) => t.id !== removeDialog.tableId);
        const nextId = remaining[0]?.id;
        router.replace(nextId ? `/workbooks/${workbookId}/${nextId}` : "/workbooks");
      }
    } catch {
      toast.error(isLastTable ? "Failed to delete workbook" : "Failed to delete table");
    } finally {
      setIsRemoving(false);
    }
  }, [activeTableId, deleteTable, deleteWorkbook, isTablesAuthReady, removeDialog.tableId, tables, workbookId, workspaceId, router]);

  const canConfirmAdd = Boolean(workspaceId && addName.trim() && addName.length <= MAX_TABLE_NAME_LENGTH);

  return (
    <div className="flex h-full min-h-0 flex-col">
      {/* Persistent "Skip" — available at every single tour step (not just while Guided Setup's
          own panel is open), top-left so it never collides with the docked panels on the right.
          Portaled to document.body so it escapes any transformed/blurred ancestor stacking context
          and sits above driver.js's overlay (z-index 10000) and popover (z-index 1e9); otherwise the
          overlay swallows the click and Skip does nothing. */}
      {isTourMode
        ? createPortal(
          <button
            type="button"
            data-tour-skip-button="true"
            onPointerDown={(event) => {
              event.preventDefault();
              event.stopPropagation();
              handleSkipTour();
            }}
            onClick={handleSkipTour}
            style={{ zIndex: 2147483647, pointerEvents: "auto" }}
            className="fixed top-4 left-4 rounded-md bg-foreground/70 px-4 py-2 text-sm font-medium text-white/90 backdrop-blur-sm transition-colors hover:bg-foreground/90 hover:text-white"
          >
            Skip
          </button>,
          document.body,
        )
        : null}

      <div className="relative min-h-0 flex-1 overflow-hidden bg-background">
        <WorkbookTableIdsContext.Provider value={tableIds}>
          {children}
        </WorkbookTableIdsContext.Provider>

        {/* While Guided Setup is open (or a picked option is creating + navigating), cover the
            canvas with a table skeleton so the user sees a "new table being set up" surface rather
            than a blank area (first table) or the previously active table bleeding through
            (additional tables). Keeping it up during `isCreatingGuidedTable` avoids a flash of the
            old table between closing the panel and the new table loading. */}
        {guidedMode !== null || isCreatingGuidedTable || pendingTableId !== null ? (
          // z-50 sits above the ag-grid canvas (which otherwise paints over a plain positioned
          // sibling). The guided setup Sheet is also z-50 but portals to <body> later in the DOM,
          // so it and its overlay paint on top of this skeleton.
          <div className="absolute inset-0 z-50 bg-background">
            <TableSkeleton />
          </div>
        ) : null}

        {/* Blocking guided panel. CSV / CRM / Lead Search / Get-data-from-existing-table all drill
            into an in-panel sub-view here instead of opening a separate modal. */}
        <GuidedSourcesPanel
          key={guidedMode ?? "closed"}
          open={guidedMode !== null}
          tableName={pendingTableName}
          showCopyFromTable={guidedMode === "additional"}
          isCreating={isCreatingGuidedTable}
          onSelect={handleGuidedSelect}
          onCancel={handleGuidedCancel}
          onFileUpload={uploadImportFile}
          onCsvImportComplete={handleGuidedCsvImportComplete}
          resolveTableId={resolveGuidedTableId}
          resolveWebhookTableId={resolveGuidedWebhookTableId}
          onDataSourceSuccess={handleGuidedDataSourceComplete}
          leadSearchActionId={LEAD_SEARCH_ACTION_ID}
          leadSearchInitialFormValues={isTourMode ? { limit: "25", job_titles: "CTO" } : undefined}
          disableOptionalFieldSelection={isTourMode}
          workbookId={workbookId}
          onCopyComplete={handleCopyComplete}
        />
      </div>

      {/* Keep strip mounted across table switches (workbook layout persists). */}
      {hasLoadedOnce ? (
        <WorkbookTablesStrip
          tables={chips}
          onSelectTable={onSelectTable}
          onAddTable={onAddTable}
          onRenameTable={onRenameTable}
          onDuplicateTable={onDuplicateTable}
          onMoveTable={onMoveTable}
          onExportTemplate={onExportTemplate}
          onDeleteTable={onDeleteTable}
          onReorder={onReorderTables}
        />
      ) : null}

      {/* "Import started" — shown after a guided CSV import enqueues its job, then redirects. */}
      <Dialog
        open={importEnqueued !== null}
        onOpenChange={(open) => {
          // Dismissing (Esc / outside click / button) just goes to the new table immediately.
          if (!open) goToImportedTable();
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Import started</DialogTitle>
          </DialogHeader>
          <div className="py-2">
            <p className="text-muted-foreground text-sm leading-relaxed">
              {importEnqueued?.message}. Redirecting to your new table in{" "}
              <span className="font-semibold">{importEnqueued?.secondsLeft}</span>…
            </p>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={addDialogOpen} onOpenChange={setAddDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>New table</DialogTitle>
            <DialogDescription>Add a new table to this workbook.</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!canConfirmAdd) return;
              void onConfirmAdd();
            }}
          >
            <div className="py-2">
              <Input
                value={addName}
                maxLength={MAX_TABLE_NAME_LENGTH}
                onChange={(e) => setAddName(e.target.value.slice(0, MAX_TABLE_NAME_LENGTH))}
                placeholder="Table name"
                autoFocus
                onFocus={(e) => e.target.select()}
              />
              <div className="flex justify-end pt-1">
                <span className="text-muted-foreground text-xs">{addName.length}/{MAX_TABLE_NAME_LENGTH}</span>
              </div>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setAddDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={!canConfirmAdd}>
                Continue
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={renameDialog.open} onOpenChange={(open) => setRenameDialog((p) => ({ ...p, open }))}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Rename table</DialogTitle>
            <DialogDescription>Update the name for this table.</DialogDescription>
          </DialogHeader>
          <div className="py-2">
            <Input
              value={renameDialog.name}
              maxLength={MAX_TABLE_NAME_LENGTH}
              onChange={(e) => setRenameDialog((p) => ({ ...p, name: e.target.value.slice(0, MAX_TABLE_NAME_LENGTH) }))}
              placeholder="Table name"
            />
            <div className="flex justify-end pt-1">
              <span className="text-muted-foreground text-xs">{renameDialog.name.length}/{MAX_TABLE_NAME_LENGTH}</span>
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setRenameDialog({ open: false, tableId: null, name: "" })}
              disabled={isRenaming}
            >
              Cancel
            </Button>
            <Button onClick={onConfirmRename} disabled={isRenaming || !renameDialog.name.trim()}>
              {isRenaming ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={moveDialog.open}
        onOpenChange={(open) => {
          if (!isMoving) setMoveDialog((p) => ({ ...p, open }));
        }}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Move table to workbook</DialogTitle>
            <DialogDescription>
              Select a destination workbook for {moveDialog.tableName || "this table"}.
            </DialogDescription>
          </DialogHeader>
          <div className="py-2">
            {isLoadingMoveWorkbooks ? (
              <div className="flex items-center gap-2 py-4 text-muted-foreground text-sm">
                <Loader2 className="h-4 w-4 animate-spin" />
                Loading workbooks...
              </div>
            ) : moveWorkbooks.length === 0 ? (
              <p className="text-muted-foreground text-sm">
                No other workbooks available in this workspace.
              </p>
            ) : (
              <div className="flex max-h-60 flex-col gap-1 overflow-y-auto">
                {moveWorkbooks.map((wb) => {
                  const selected = wb.id === selectedMoveWorkbookId;
                  return (
                    <button
                      key={wb.id}
                      type="button"
                      onClick={() => setSelectedMoveWorkbookId(wb.id)}
                      className={[
                        "flex w-full items-center justify-between rounded-md border px-3 py-2 text-left text-sm transition-colors",
                        selected
                          ? "border-primary bg-accent font-medium text-foreground"
                          : "border-border hover:bg-accent/50",
                      ].join(" ")}
                    >
                      <span className="truncate">{wb.name}</span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setMoveDialog({ open: false, tableId: null, tableName: "" })}
              disabled={isMoving}
            >
              Cancel
            </Button>
            <Button
              type="button"
              onClick={() => void onConfirmMove()}
              disabled={isMoving || isLoadingMoveWorkbooks || !selectedMoveWorkbookId}
            >
              {isMoving ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Move
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={removeDialog.open} onOpenChange={(open) => setRemoveDialog((p) => ({ ...p, open }))}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {removeDialog.isLastTable ? "Delete workbook" : "Delete table"}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {removeDialog.isLastTable
                ? "This is the last table in this workbook. Deleting it will also permanently delete the entire workbook for everyone in this workspace. This action cannot be undone."
                : "This will permanently delete the table for everyone in this workspace."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter className="justify-between! sm:justify-between!">
            <AlertDialogAction onClick={onConfirmRemove} className="bg-destructive hover:bg-destructive/90" disabled={isRemoving}>
              {isRemoving ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              {removeDialog.isLastTable ? "Delete table & workbook" : "Delete"}
            </AlertDialogAction>
            <AlertDialogCancel disabled={isRemoving}>Cancel</AlertDialogCancel>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
