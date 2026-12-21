import { configureStore, combineReducers } from "@reduxjs/toolkit";
import {
  persistStore,
  persistReducer,
  FLUSH,
  REHYDRATE,
  PAUSE,
  PERSIST,
  PURGE,
  REGISTER,
} from "redux-persist";
import storage from "redux-persist/lib/storage";
import { userSlice } from "./slices/userSlice";
import { uiSlice } from "./slices/uiSlice";
import { apiSlice } from "./slices/apiSlice";
import { workspaceSlice } from "./slices/workspaceSlice";
import { workbookSlice } from "./slices/workbookSlice";
import billingReducer from "@/billing/billingSlice";
import { rootMiddleware } from "./middleware";
import { baseApi } from "./api/baseApi";
import { createSentryMiddleware } from "@repo/observability/middleware";

// Persist configuration
const persistConfig = {
  key: "root",
  storage,
  whitelist: ["ui"], // Persist UI preferences only
  blacklist: ["api", "user", "billing", "workspace", "workbook", "texauApi"], // Never persist user, API, workspace/workbook, billing, or RTK Query state
};

// UI-specific persist config
const uiPersistConfig = {
  key: "ui",
  storage,
  whitelist: ["sidebar"], // Persist UI preferences
};

// Root reducer
const rootReducer = combineReducers({
  user: userSlice.reducer,
  workspace: workspaceSlice.reducer,
  workbook: workbookSlice.reducer,
  ui: persistReducer(uiPersistConfig, uiSlice.reducer),
  api: apiSlice.reducer,
  billing: billingReducer,
  [baseApi.reducerPath]: baseApi.reducer,
});

// Persisted reducer
const persistedReducer = persistReducer(persistConfig, rootReducer);

// Create Sentry middleware for Redux
const sentryMiddleware = createSentryMiddleware({
  // Filter out noisy actions from breadcrumbs
  actionFilter: (action) => {
    const noisyPrefixes = [
      "persist/",
      "@@redux/",
      "FLUSH",
      "REHYDRATE",
      "PAUSE",
      "PERSIST",
      "PURGE",
      "REGISTER",
    ];
    return !noisyPrefixes.some((prefix) => action.type.startsWith(prefix));
  },
  // Exclude sensitive state paths
  excludeStatePaths: [
    "user.currentUser.token",
    "user.currentUser.apiKey",
    "api.tokens",
    "_persist",
  ],
  // Capture state on errors
  captureStateOnError: true,
  // Include payloads (will be sanitized)
  capturePayloads: true,
});

// Middleware configuration
const middleware = [
  // Custom middleware
  ...rootMiddleware,
  // Sentry middleware for action tracking and error context
  sentryMiddleware,
];

// Store configuration
export const store = configureStore({
  reducer: persistedReducer,
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware({
      serializableCheck: {
        ignoredActions: [FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER],
        ignoredPaths: ["_persist"],
      },
      immutableCheck: {
        ignoredPaths: ["_persist"],
      },
    }).concat(middleware).concat(baseApi.middleware),

  // Development tools
  devTools: process.env.NODE_ENV !== "production",

  // Preloaded state for SSR
  preloadedState: undefined,
});

// Persistor
export const persistor = persistStore(store);

// Types
export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;

// Store utilities
export const createStore = () => {
  return configureStore({
    reducer: persistedReducer,
    middleware: (getDefaultMiddleware) =>
      getDefaultMiddleware({
        serializableCheck: {
          ignoredActions: [FLUSH, REHYDRATE, PAUSE, PERSIST, PURGE, REGISTER],
          ignoredPaths: ["_persist"],
        },
        immutableCheck: {
          ignoredPaths: ["_persist"],
        },
      }).concat(middleware).concat(baseApi.middleware),
    devTools: process.env.NODE_ENV !== "production",
  });
};
