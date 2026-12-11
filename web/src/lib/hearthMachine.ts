/**
 * True when this page was opened on the Hearth machine itself (the wall's
 * kiosk opens localhost), not from a phone or laptop on the network.
 */
export function onHearthMachine(): boolean {
  return ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname);
}
