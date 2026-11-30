import { ReadClipboardText, WriteClipboardText } from "../../../wailsjs/go/main/App";

// Bound the allocation before decoding an application-provided clipboard write.
const maxOsc52Bytes = 1024 * 1024;

export function decodeOsc52Copy(data: string): string | null {
  const separator = data.indexOf(";");
  if (separator < 0) return null;
  const targets = data.slice(0, separator);
  // Windows has one clipboard. Accept the default or a list containing
  // clipboard (c) or select (s), and ignore X11-only selection requests.
  if (targets && (!/^[cpqs0-7]+$/.test(targets) || !/[cs]/.test(targets))) return null;
  const encoded = data.slice(separator + 1);
  if (!encoded || encoded === "?" || encoded.length > 4 * Math.ceil(maxOsc52Bytes / 3)) return null;
  try {
    const binary = atob(encoded);
    if (!binary.length || binary.length > maxOsc52Bytes || binary.includes("\0")) return null;
    const bytes = Uint8Array.from(binary, char => char.charCodeAt(0));
    return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes);
  } catch {
    return null;
  }
}

// Prefer the desktop bridge: browser clipboard access depends on WebView focus
// and user activation. The fallback also lets the frontend run in a browser.
export async function readTerminalClipboard(): Promise<string> {
  try {
    return await ReadClipboardText();
  } catch (error) {
    if (!navigator.clipboard?.readText) throw error;
    return navigator.clipboard.readText();
  }
}

export async function writeTerminalClipboard(text: string): Promise<void> {
  try {
    await WriteClipboardText(text);
  } catch (error) {
    if (!navigator.clipboard?.writeText) throw error;
    await navigator.clipboard.writeText(text);
  }
}
