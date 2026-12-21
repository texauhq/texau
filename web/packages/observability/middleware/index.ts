/**
 * @fileoverview Sentry Middleware for Redux & State Management
 *
 * Provides middleware for integrating Sentry with Redux Toolkit.
 * Captures breadcrumbs for actions and state snapshots on errors.
 */

export { createSentryMiddleware, type SentryMiddlewareOptions } from './sentryReduxMiddleware';
