"use client";

// @ts-ignore — CSS side-effect import, no type declarations needed
import "driver.js/dist/driver.css";
// @ts-ignore — local CSS override, no type declarations needed
import "./tour.css";
import { useCallback, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

const TOUR_WORKBOOK_NAME = "My First Workbook";

interface TourCallbacks {
  openCreateDialog: () => void;
  closeCreateDialog: () => void;
  setCreateForm: (form: { name: string; description: string; tableName: string }) => void;
  triggerCreate: () => void;
}

export function useWorkbookTour({ openCreateDialog, closeCreateDialog, setCreateForm, triggerCreate }: TourCallbacks) {
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const startedRef = useRef(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Holds the live driver instance so button-click handler and stopTour can reach it
  const driverRef = useRef<any>(null);
  const tourFiredCreateRef = useRef(false);
  // Drives the persistent "Skip" button's visibility (mirrors the in-table tour).
  const [isTourActive, setIsTourActive] = useState(false);

  const openCreateDialogRef = useRef(openCreateDialog);
  const closeCreateDialogRef = useRef(closeCreateDialog);
  const setCreateFormRef = useRef(setCreateForm);
  const triggerCreateRef = useRef(triggerCreate);
  openCreateDialogRef.current = openCreateDialog;
  closeCreateDialogRef.current = closeCreateDialog;
  setCreateFormRef.current = setCreateForm;
  triggerCreateRef.current = triggerCreate;

  const stopTour = useCallback(() => {
    const d = driverRef.current;
    if (!d) return;
    // If stopped while on the create step (user clicked actual button instead of tour Next),
    // still treat it as a tour-triggered create so the layout tour continues.
    if (d.getActiveIndex?.() === 2) {
      tourFiredCreateRef.current = true;
    }
    driverRef.current = null;
    setIsTourActive(false);
    d.destroy();
  }, []);

  // Persistent "Skip" — end the tour and close the create dialog, without treating a
  // step-2 exit as a tour-driven create (that's stopTour's job when the real Create is clicked).
  const skipTour = useCallback(() => {
    const d = driverRef.current;
    driverRef.current = null;
    setIsTourActive(false);
    closeCreateDialogRef.current();
    d?.destroy();
  }, []);

  useEffect(() => {
    if (!isTourActive) return;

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
      skipTour();
    };

    document.addEventListener("pointerdown", onSkipPointerDown, true);
    return () => document.removeEventListener("pointerdown", onSkipPointerDown, true);
  }, [isTourActive, skipTour]);

  const startTour = useCallback(async () => {
    try {
      const { driver } = await import("driver.js");

      const driverObj = driver({
        showProgress: false,
        allowClose: true,
        // Backdrop click must NOT end the tour — only the X (close) button does.
        overlayClickBehavior: () => {},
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
        steps: [
          {
            element: '[data-tour="new-workbook-btn"]',
            popover: {
              // The button sits in the top-right corner, so the default (bottom) placement
              // clamps back onto it. Anchor to the left where there's room — no overlap.
              side: "left",
              align: "start",
              title: "Create your first Workbook",
              description: "Workbooks group related automation tables. Let's build one now.",
              nextBtnText: "Create →",
              onNextClick: () => {
                openCreateDialogRef.current();
                setCreateFormRef.current({ name: TOUR_WORKBOOK_NAME, description: "", tableName: "My First Table" });
                setTimeout(() => driverObj.moveNext(), 300);
              },
            },
          },
          {
            element: '[data-tour="workbook-name-input"]',
            popover: {
              title: "Name your Workbook",
              description: `We've pre-filled the name "${TOUR_WORKBOOK_NAME}". Click Next to continue.`,
              onPrevClick: () => {
                closeCreateDialogRef.current();
                setTimeout(() => driverObj.drive(0), 300);
              },
            },
          },
          {
            element: '[data-tour="workbook-create-btn"]',
            popover: {
              title: "Create your Workbook",
              description: "Click to create your first workbook and start automating.",
              nextBtnText: "Create Workbook",
              onNextClick: () => {
                tourFiredCreateRef.current = true;
                driverRef.current = null;
                setIsTourActive(false);
                driverObj.destroy();
                triggerCreateRef.current();
              },
              onPrevClick: () => {
                driverObj.movePrevious();
              },
            },
          },
        ],
        onDestroyStarted: () => {
          closeCreateDialogRef.current();
          driverRef.current = null;
          setIsTourActive(false);
          driverObj.destroy();
        },
      });

      driverRef.current = driverObj;
      setIsTourActive(true);
      driverObj.drive();
    } catch (err) {
      // biome-ignore lint/suspicious/noConsole: tour debugging
      console.error("[Tour] Error in startTour:", err);
    }
  }, []);

  // Cancel timer only on unmount
  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, []);

  useEffect(() => {
    const tourParam = searchParams.get("tour");
    if (tourParam !== "1" || startedRef.current) return;

    timerRef.current = setTimeout(() => {
      if (startedRef.current) return;
      startedRef.current = true;
      timerRef.current = null;

      const params = new URLSearchParams(searchParams.toString());
      params.delete("tour");
      const next = params.toString() ? `${pathname}?${params.toString()}` : pathname;
      router.replace(next);
      startTour();
    }, 100);
  }, [searchParams, pathname, router, startTour]);

  // Called when the user clicks the actual New Workbook button while tour is on step 0
  const onNewWorkbookBtnClick = useCallback(() => {
    const d = driverRef.current;
    if (!d) return;
    if (d.getActiveIndex?.() === 0) {
      setCreateFormRef.current({ name: TOUR_WORKBOOK_NAME, description: "", tableName: "My First Table" });
      setTimeout(() => d.moveNext(), 300);
    }
  }, []);

  // Consumed once by onCreate to append &tour=1 to the post-create navigation URL.
  const consumeTourCreate = useCallback(() => {
    const v = tourFiredCreateRef.current;
    tourFiredCreateRef.current = false;
    return v;
  }, []);

  return { onNewWorkbookBtnClick, stopTour, consumeTourCreate, isTourActive, skipTour };
}
