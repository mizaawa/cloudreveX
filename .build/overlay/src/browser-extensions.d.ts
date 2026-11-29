interface Window {
  ZIP: new (source: { start?(): void; pull(controller: { close(): void; enqueue(entry: { name: string; stream: () => ReadableStream<Uint8Array> }): void }): Promise<void> }) => ReadableStream<Uint8Array>;
  Cap?: unknown;
  CAP_CUSTOM_WASM_URL?: string;
}
interface Navigator {
  readonly userAgentData?: { readonly platform: string };
}
