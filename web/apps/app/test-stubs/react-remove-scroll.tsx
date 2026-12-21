// Test-only stub. Radix resolves a react-remove-scroll copy bound to React 19.1.0
// (design-system's pin) while the app runs 19.2.1, which breaks hooks in jsdom.
export const RemoveScroll = ({ children }: { children?: unknown }) => children as never;
export default RemoveScroll;
