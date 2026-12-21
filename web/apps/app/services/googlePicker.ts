/**
 * Google Picker helper utility for native Google Sheets (`drive.file`) integration.
 *
 * Lazily loads Google's `apis.google.com/js/api.js` client and opens a Drive Picker
 * scoped to Google Spreadsheets so users can grant per-file access under `drive.file`.
 */

const GAPI_SCRIPT_URL = 'https://apis.google.com/js/api.js';
export const GOOGLE_SHEETS_MIME_TYPE = 'application/vnd.google-apps.spreadsheet';

export interface GooglePickedFile {
  id: string;
  name: string;
  mimeType: string;
  url?: string;
}

export interface GooglePickerOptions {
  /** OAuth2 access token with `drive.file` scope. */
  accessToken: string;
  /** Google Cloud browser API key enabled for the Google Picker API. */
  apiKey: string;
  /** Optional Google Cloud project number (App ID) to bind `drive.file` grants. */
  appId?: string;
  /** Optional MIME type filter; defaults to Google Sheets. */
  mimeTypes?: string[];
  /** Optional title displayed in the picker dialog. */
  title?: string;
  /** Allow selecting multiple spreadsheets (defaults to false). */
  multiSelect?: boolean;
}

interface GapiWindow extends Window {
  gapi?: {
    load: (moduleName: string, options: { callback: () => void; onerror?: () => void }) => void;
  };
  google?: {
    picker?: {
      ViewId: { DOCS: string; SPREADSHEETS: string };
      Feature: { MULTISELECT_ENABLED: string; NAV_HIDDEN: string };
      Action: { PICKED: string; CANCEL: string };
      Response: { ACTION: string; DOCUMENTS: string };
      Document: { ID: string; NAME: string; MIME_TYPE: string; URL: string };
      DocsView: new (viewId?: string) => {
        setMimeTypes: (mimeTypes: string) => unknown;
        setIncludeFolders: (include: boolean) => unknown;
      };
      PickerBuilder: new () => {
        setOAuthToken: (token: string) => unknown;
        setDeveloperKey: (key: string) => unknown;
        setAppId: (appId: string) => unknown;
        setTitle: (title: string) => unknown;
        addView: (view: unknown) => unknown;
        enableFeature: (feature: string) => unknown;
        setCallback: (cb: (data: Record<string, unknown>) => void) => unknown;
        build: () => { setVisible: (visible: boolean) => void };
      };
    };
  };
}

let pickerLoadPromise: Promise<void> | null = null;

function loadGapiScript(): Promise<void> {
  if (typeof window === 'undefined') {
    return Promise.reject(new Error('Google Picker is only available in the browser'));
  }

  const win = window as GapiWindow;
  if (win.gapi) {
    return Promise.resolve();
  }

  return new Promise<void>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[src="${GAPI_SCRIPT_URL}"]`);
    if (existing) {
      existing.addEventListener('load', () => resolve(), { once: true });
      existing.addEventListener('error', () => reject(new Error('Failed to load Google API script')), {
        once: true,
      });
      return;
    }

    const script = document.createElement('script');
    script.src = GAPI_SCRIPT_URL;
    script.async = true;
    script.defer = true;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error('Failed to load Google API script'));
    document.head.appendChild(script);
  });
}

/**
 * Loads `gapi` and its `picker` module once per page lifecycle.
 */
export function ensureGooglePickerLoaded(): Promise<void> {
  if (pickerLoadPromise) {
    return pickerLoadPromise;
  }

  pickerLoadPromise = loadGapiScript().then(
    () =>
      new Promise<void>((resolve, reject) => {
        const win = window as GapiWindow;
        if (win.google?.picker) {
          resolve();
          return;
        }
        if (!win.gapi) {
          reject(new Error('Google API client failed to initialize'));
          return;
        }
        win.gapi.load('picker', {
          callback: () => resolve(),
          onerror: () => reject(new Error('Failed to load Google Picker module')),
        });
      })
  );

  pickerLoadPromise.catch(() => {
    pickerLoadPromise = null;
  });

  return pickerLoadPromise;
}

/**
 * Opens the native Google Picker for selecting a Google Sheet (or multiple sheets)
 * under the `drive.file` scope. Resolves to the selected file(s), or `null` if cancelled.
 */
export async function openGoogleSheetsPicker(
  options: GooglePickerOptions
): Promise<GooglePickedFile[] | null> {
  if (!options.accessToken) {
    throw new Error('Google OAuth access token is required to open the picker');
  }
  if (!options.apiKey) {
    throw new Error('Google Picker API key is required');
  }

  await ensureGooglePickerLoaded();

  const pickerNs = (window as GapiWindow).google?.picker;
  if (!pickerNs) {
    throw new Error('Google Picker is unavailable');
  }

  const mimeTypes = options.mimeTypes?.length ? options.mimeTypes : [GOOGLE_SHEETS_MIME_TYPE];

  return new Promise<GooglePickedFile[] | null>((resolve) => {
    const view = new pickerNs.DocsView(pickerNs.ViewId.SPREADSHEETS);
    view.setMimeTypes(mimeTypes.join(','));
    view.setIncludeFolders(false);

    const builder = new pickerNs.PickerBuilder();
    builder.setOAuthToken(options.accessToken);
    builder.setDeveloperKey(options.apiKey);
    if (options.appId) {
      builder.setAppId(options.appId);
    }
    if (options.title) {
      builder.setTitle(options.title);
    }
    builder.addView(view);
    if (options.multiSelect) {
      builder.enableFeature(pickerNs.Feature.MULTISELECT_ENABLED);
    }

    builder.setCallback((data: Record<string, unknown>) => {
      const action = data[pickerNs.Response.ACTION];
      if (action === pickerNs.Action.CANCEL) {
        resolve(null);
        return;
      }
      if (action === pickerNs.Action.PICKED) {
        const docs = (data[pickerNs.Response.DOCUMENTS] as Array<Record<string, unknown>>) ?? [];
        const picked: GooglePickedFile[] = docs.map((doc) => ({
          id: String(doc[pickerNs.Document.ID] ?? ''),
          name: String(doc[pickerNs.Document.NAME] ?? ''),
          mimeType: String(doc[pickerNs.Document.MIME_TYPE] ?? GOOGLE_SHEETS_MIME_TYPE),
          url: doc[pickerNs.Document.URL] ? String(doc[pickerNs.Document.URL]) : undefined,
        }));
        resolve(picked);
      }
    });

    const picker = builder.build();
    picker.setVisible(true);
  });
}
